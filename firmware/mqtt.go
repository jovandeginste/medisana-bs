//go:build tinygo

package main

import (
	"context"
	"errors"
	"net"
	"time"

	mqtt "github.com/soypat/natiu-mqtt"
)

type publisher struct {
	cfg        Config
	clientID   string
	discovered [maxPersonID]bool
}

func newPublisher(cfg Config) *publisher {
	return &publisher{
		cfg:      cfg,
		clientID: mqttClientID(cfg.DeviceID),
	}
}

// publishUpdates sends discovery and state messages for all people with pending updates.
func (p *publisher) publishUpdates(state *scaleState) error {
	if !state.hasUpdates() {
		return nil
	}

	host := normalizeMQTTBroker(p.cfg.MQTTHost)
	if host == "" {
		state.clearUpdates()

		return nil
	}

	conn, err := net.Dial("tcp", host)
	if err != nil {
		return err
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))

	client := mqtt.NewClient(mqtt.ClientConfig{
		Decoder: mqtt.DecoderNoAlloc{UserBuffer: make([]byte, 512)},
	})

	var vc mqtt.VariablesConnect
	vc.SetDefaultMQTT([]byte(p.clientID))
	vc.KeepAlive = 30
	if p.cfg.MQTTUsername != "" {
		vc.Username = []byte(p.cfg.MQTTUsername)
	}

	if p.cfg.MQTTPassword != "" && p.cfg.MQTTUsername != "" {
		vc.Password = []byte(p.cfg.MQTTPassword)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = client.Connect(ctx, conn, &vc)
	cancel()

	if err != nil {
		return err
	}

	updates := state.updates()
	for _, update := range updates {
		if err := p.publishPerson(client, update); err != nil {
			return err
		}
	}

	if err := client.Disconnect(errors.New("measurements published")); err != nil {
		return err
	}

	println("MQTT published updates:", len(updates))

	state.clearUpdates()

	return nil
}

func (p *publisher) publishPerson(client *mqtt.Client, update pendingUpdate) error {
	identifier := personIdentifier(p.cfg.Device, update.ID)

	if !p.discovered[update.ID-1] {
		publishFlags, err := mqtt.NewPublishFlags(mqtt.QoS0, false, false)
		if err != nil {
			return err
		}

		for _, m := range haMeasurements {
			if err := publishMessage(client, publishFlags, discoveryTopic(identifier, m.HAValue), buildDiscoveryPayload(p.cfg.Device, update.ID, m)); err != nil {
				return err
			}
		}

		p.discovered[update.ID-1] = true
	}

	publishFlags, err := mqtt.NewPublishFlags(mqtt.QoS0, false, false)
	if err != nil {
		return err
	}

	return publishMessage(client, publishFlags, stateTopic(identifier), buildStatePayload(update.Metric))
}

func publishMessage(client *mqtt.Client, flags mqtt.PacketFlags, topic string, payload []byte) error {
	variables := mqtt.VariablesPublish{
		TopicName:        []byte(topic),
		PacketIdentifier: 1,
	}

	return client.PublishPayload(flags, variables, payload)
}
