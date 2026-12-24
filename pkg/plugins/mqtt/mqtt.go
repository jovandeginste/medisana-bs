// Package mqtt publishes measurements to an MQTT broker, including Home Assistant auto discovery.
package mqtt

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	mqttclient "github.com/eclipse/paho.mqtt.golang"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

const resendInterval = 300 * time.Second

//nolint:gochecknoinits // plugins register themselves with the registry.
func init() {
	plugins.Register("mqtt", New)
}

// measurement describes one Home Assistant sensor.
type measurement struct {
	HAValue    string
	ScaleValue string
	Name       string
	Icon       string
	Unit       string
	// StateClass is nil when Home Assistant's default ("measurement") should be used.
	StateClass  *string
	DeviceClass string
}

const (
	valueWeight    = "weight"
	valueTimestamp = "timestamp"
	valueBone      = "bone"
)

var measurements = []measurement{
	{HAValue: "name", ScaleValue: "name", Name: "Name", Icon: "card-account-details-outline", StateClass: new("")},
	{HAValue: valueWeight, ScaleValue: valueWeight, Name: "Weight", Icon: "scale-bathroom", Unit: "kg", DeviceClass: valueWeight},
	// A timestamp sensor must not declare the measurement state class.
	{HAValue: valueTimestamp, ScaleValue: valueTimestamp, Name: "Last measurement", Icon: "calendar-clock-outline", StateClass: new(""), DeviceClass: valueTimestamp},
	{HAValue: "calories", ScaleValue: "kcal", Name: "Calories", Icon: "fire", Unit: "kcal"},
	{HAValue: "fat", ScaleValue: "fat", Name: "Fat", Icon: "account-group", Unit: "%"},
	{HAValue: "water", ScaleValue: "tbw", Name: "Water Ratio", Icon: "water-opacity", Unit: "%"},
	{HAValue: "muscle", ScaleValue: "muscle", Name: "Muscle Ratio", Icon: "weight-lifter", Unit: "%"},
	{HAValue: valueBone, ScaleValue: valueBone, Name: "Bone Mass", Icon: valueBone, Unit: "kg", DeviceClass: valueWeight},
	{HAValue: "bmi", ScaleValue: "bmi", Name: "BMI", Icon: "calculator-variant-outline"},
}

// MQTT contains configuration for the MQTT plugin.
type MQTT struct {
	host     string
	username string
	password string
	model    string

	client mqttclient.Client
	log    *slog.Logger

	latest map[int]*model.BodyMetric
	mu     sync.Mutex
}

// New creates an MQTT plugin from the application configuration.
func New(cfg config.Config) plugins.Plugin {
	c := cfg.Plugins["mqtt"]

	p := &MQTT{
		host:     c.Host,
		username: c.Username,
		password: c.Password,
		model:    cfg.Device,
		log:      slog.With("plugin", "MQTT"),
		latest:   map[int]*model.BodyMetric{},
	}

	p.client = mqttclient.NewClient(
		mqttclient.NewClientOptions().
			AddBroker(p.host).
			SetUsername(p.username).
			SetPassword(p.password),
	)

	p.log.Debug("MQTT plugin initialized", "model", p.model, "host", p.host, "username", p.username)

	return p
}

// Name returns the name of the plugin.
func (p *MQTT) Name() string {
	return "MQTT"
}

func (p *MQTT) ensureConnected() error {
	if p.client.IsConnected() && p.client.IsConnectionOpen() {
		return nil
	}

	if token := p.client.Connect(); token.Wait() && token.Error() != nil {
		return token.Error()
	}

	return nil
}

type deviceStruct struct {
	Model        string   `json:"mdl"`
	Name         string   `json:"name"`
	Manufacturer string   `json:"mf"`
	Identifiers  []string `json:"identifiers"`
}

type payload struct {
	Name              string       `json:"name"`
	ValueTemplate     string       `json:"value_template"`
	UnitOfMeasurement string       `json:"unit_of_measurement,omitempty"`
	Icon              string       `json:"icon"`
	StateTopic        string       `json:"state_topic"`
	ObjectID          string       `json:"object_id"`
	UniqueID          string       `json:"unique_id"`
	Device            deviceStruct `json:"device"`
	StateClass        string       `json:"state_class,omitempty"`
	DeviceClass       string       `json:"device_class,omitempty"`
}

func (p *MQTT) broadcastAutoDiscover(person *model.PersonMetrics) error {
	identifier := strings.ToLower(fmt.Sprintf("%s_person_%d", p.model, person.Person))

	if err := p.ensureConnected(); err != nil {
		return err
	}

	for _, m := range measurements {
		measurementIdentifier := fmt.Sprintf("%s_%s", identifier, m.HAValue)
		device := deviceStruct{
			Model:        p.model,
			Name:         identifier,
			Manufacturer: "Medisana",
			Identifiers:  []string{identifier},
		}

		adTopic := fmt.Sprintf("homeassistant/sensor/%s/%s/config", identifier, m.HAValue)

		adPayload := payload{
			Name:              m.Name,
			ValueTemplate:     fmt.Sprintf("{{ value_json.%s }}", m.ScaleValue),
			UnitOfMeasurement: m.Unit,
			Icon:              "mdi:" + m.Icon,
			StateTopic:        fmt.Sprintf("homeassistant/sensor/%s/state", identifier),
			ObjectID:          measurementIdentifier,
			UniqueID:          measurementIdentifier,
			Device:            device,
		}

		adPayload.StateClass = "measurement"
		if m.StateClass != nil {
			adPayload.StateClass = *m.StateClass
		}

		adPayload.DeviceClass = m.DeviceClass

		j, err := json.Marshal(adPayload)
		if err != nil {
			return err
		}

		p.log.Debug("Publishing auto discovery", "measurement", m.ScaleValue, "topic", adTopic)
		p.log.Debug("Payload", "payload", string(j))

		if token := p.client.Publish(adTopic, 1, true, j); token.Wait() && token.Error() != nil {
			return token.Error()
		}
	}

	return nil
}

// ParseData stores and publishes the latest measurement of a person.
func (p *MQTT) ParseData(person *model.PersonMetrics) error {
	p.log.Info("Parsing new data", "person_id", person.Person, "name", person.Name)

	lastMetric := person.LastMetric()
	if lastMetric == nil {
		return nil
	}

	p.mu.Lock()

	p.latest[person.Person] = lastMetric

	p.mu.Unlock()

	return p.sendLastMetric(person.Person)
}

func (p *MQTT) sendLastMetric(personID int) error {
	p.mu.Lock()

	lastMetric := p.latest[personID]

	p.mu.Unlock()

	if lastMetric == nil {
		return nil
	}

	identifier := strings.ToLower(fmt.Sprintf("%s_person_%d", p.model, personID))
	stateTopic := fmt.Sprintf("homeassistant/sensor/%s/state", identifier)

	j, err := json.Marshal(*lastMetric)
	if err != nil {
		return err
	}

	p.log.Info("Publishing measurement", "identifier", identifier, "topic", stateTopic)
	p.log.Info("Payload", "payload", string(j))

	if err := p.ensureConnected(); err != nil {
		return err
	}

	if token := p.client.Publish(stateTopic, 1, true, j); token.Wait() && token.Error() != nil {
		return token.Error()
	}

	return nil
}

// InitializeData broadcasts the Home Assistant discovery data and resends the last metric periodically.
func (p *MQTT) InitializeData(person *model.PersonMetrics) error {
	p.log.Info("Initializing last data", "person_id", person.Person, "name", person.Name)

	if err := p.broadcastAutoDiscover(person); err != nil {
		return fmt.Errorf("broadcast auto discovery: %w", err)
	}

	go func() {
		ticker := time.NewTicker(resendInterval)
		defer ticker.Stop()

		for range ticker.C {
			if err := p.sendLastMetric(person.Person); err != nil {
				p.log.Error("Error sending periodic metric", "err", err)
			}
		}
	}()

	return nil
}
