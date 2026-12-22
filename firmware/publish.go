package main

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// haMeasurement describes one Home Assistant sensor, mirroring pkg/plugins/mqtt.
type haMeasurement struct {
	HAValue     string
	ScaleValue  string
	Name        string
	Icon        string
	Unit        string
	StateClass  string
	DeviceClass string
}

var haMeasurements = []haMeasurement{
	{HAValue: "name", ScaleValue: "name", Name: "Name", Icon: "card-account-details-outline"},
	{HAValue: "weight", ScaleValue: "weight", Name: "Weight", Icon: "scale-bathroom", Unit: "kg", StateClass: "measurement", DeviceClass: "weight"},
	{HAValue: "timestamp", ScaleValue: "timestamp", Name: "Last measurement", Icon: "calendar-clock-outline", DeviceClass: "timestamp"},
	{HAValue: "calories", ScaleValue: "kcal", Name: "Calories", Icon: "fire", Unit: "kcal", StateClass: "measurement"},
	{HAValue: "fat", ScaleValue: "fat", Name: "Fat", Icon: "account-group", Unit: "%", StateClass: "measurement"},
	{HAValue: "water", ScaleValue: "tbw", Name: "Water Ratio", Icon: "water-opacity", Unit: "%", StateClass: "measurement"},
	{HAValue: "muscle", ScaleValue: "muscle", Name: "Muscle Ratio", Icon: "weight-lifter", Unit: "%", StateClass: "measurement"},
	{HAValue: "bone", ScaleValue: "bone", Name: "Bone Mass", Icon: "bone", Unit: "kg", StateClass: "measurement", DeviceClass: "weight"},
	{HAValue: "bmi", ScaleValue: "bmi", Name: "BMI", Icon: "calculator-variant-outline", StateClass: "measurement"},
}

func personIdentifier(device string, personID int) string {
	return asciiLower(device + "_person_" + strconv.Itoa(personID))
}

func discoveryTopic(identifier, haValue string) string {
	return "homeassistant/sensor/" + identifier + "/" + haValue + "/config"
}

func stateTopic(identifier string) string {
	return "homeassistant/sensor/" + identifier + "/state"
}

func asciiLower(s string) string {
	b := []byte(s)

	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}

	return string(b)
}

func appendJSONString(dst []byte, s string) []byte {
	dst = append(dst, '"')

	for i := range len(s) {
		c := s[i]
		switch c {
		case '"':
			dst = append(dst, '\\', '"')
		case '\\':
			dst = append(dst, '\\', '\\')
		case '\b':
			dst = append(dst, '\\', 'b')
		case '\f':
			dst = append(dst, '\\', 'f')
		case '\n':
			dst = append(dst, '\\', 'n')
		case '\r':
			dst = append(dst, '\\', 'r')
		case '\t':
			dst = append(dst, '\\', 't')
		default:
			if c < 0x20 {
				const hexDigits = "0123456789abcdef"
				dst = append(dst, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0x0f])
			} else {
				dst = append(dst, c)
			}
		}
	}

	return append(dst, '"')
}

func appendJSONFloat(dst []byte, value float32) []byte {
	f := float64(value)
	if f == 0 {
		return append(dst, '0')
	}

	abs := math.Abs(f)
	format := byte('f')
	if abs < 1e-6 || abs >= 1e21 {
		format = 'e'
	}

	return strconv.AppendFloat(dst, f, format, -1, 32)
}

func formatTimestamp(timestamp int64) string {
	t := time.Unix(timestamp, 0).UTC()
	year, month, day := t.Date()
	hour, minute, second := t.Clock()

	var buf [25]byte
	b := buf[:0]

	b = append4(b, year)
	b = append(b, '-')
	b = append2(b, int(month))
	b = append(b, '-')
	b = append2(b, day)
	b = append(b, 'T')
	b = append2(b, hour)
	b = append(b, ':')
	b = append2(b, minute)
	b = append(b, ':')
	b = append2(b, second)
	b = append(b, 'Z')

	return string(b)
}

func append4(dst []byte, n int) []byte {
	dst = append(dst, byte('0'+(n/1000)%10))
	dst = append(dst, byte('0'+(n/100)%10))
	dst = append(dst, byte('0'+(n/10)%10))
	dst = append(dst, byte('0'+n%10))

	return dst
}

func append2(dst []byte, n int) []byte {
	dst = append(dst, byte('0'+(n/10)%10))
	dst = append(dst, byte('0'+n%10))

	return dst
}

// buildDiscoveryPayload builds the Home Assistant MQTT discovery payload.
func buildDiscoveryPayload(device string, personID int, m haMeasurement) []byte {
	identifier := personIdentifier(device, personID)

	return appendDiscoveryPayload(make([]byte, 0, 384), identifier, stateTopic(identifier), device, m)
}

func appendDiscoveryPayload(b []byte, identifier, stateTopicName, device string, m haMeasurement) []byte {
	measurementID := identifier + "_" + m.HAValue

	b = append(b, `{"name":`...)
	b = appendJSONString(b, m.Name)
	b = append(b, `,"value_template":`...)
	b = appendJSONString(b, "{{ value_json."+m.ScaleValue+" }}")

	if m.Unit != "" {
		b = append(b, `,"unit_of_measurement":`...)
		b = appendJSONString(b, m.Unit)
	}

	b = append(b, `,"icon":`...)
	b = appendJSONString(b, "mdi:"+m.Icon)
	b = append(b, `,"state_topic":`...)
	b = appendJSONString(b, stateTopicName)
	b = append(b, `,"object_id":`...)
	b = appendJSONString(b, measurementID)
	b = append(b, `,"unique_id":`...)
	b = appendJSONString(b, measurementID)
	b = append(b, `,"device":{"mdl":`...)
	b = appendJSONString(b, device)
	b = append(b, `,"name":`...)
	b = appendJSONString(b, identifier)
	b = append(b, `,"mf":"Medisana","identifiers":[`...)
	b = appendJSONString(b, identifier)
	b = append(b, `]}`...)

	if m.StateClass != "" {
		b = append(b, `,"state_class":`...)
		b = appendJSONString(b, m.StateClass)
	}

	if m.DeviceClass != "" {
		b = append(b, `,"device_class":`...)
		b = appendJSONString(b, m.DeviceClass)
	}

	return append(b, '}')
}

// buildStatePayload builds the measurement state payload.
func buildStatePayload(metric BodyMetric) []byte {
	return appendStatePayload(make([]byte, 0, 192), metric)
}

func appendStatePayload(b []byte, metric BodyMetric) []byte {
	b = append(b, `{"name":`...)
	b = appendJSONString(b, metric.Name)
	b = append(b, `,"timestamp":`...)
	b = appendJSONString(b, formatTimestamp(metric.Timestamp))
	b = append(b, `,"weight":`...)
	b = appendJSONFloat(b, metric.Weight)
	b = append(b, `,"fat":`...)
	b = appendJSONFloat(b, metric.Fat)
	b = append(b, `,"muscle":`...)
	b = appendJSONFloat(b, metric.Muscle)
	b = append(b, `,"bone":`...)
	b = appendJSONFloat(b, metric.Bone)
	b = append(b, `,"tbw":`...)
	b = appendJSONFloat(b, metric.Tbw)
	b = append(b, `,"kcal":`...)
	b = strconv.AppendInt(b, int64(metric.Kcal), 10)
	b = append(b, `,"bmi":`...)
	b = appendJSONFloat(b, metric.Bmi)

	return append(b, '}')
}

// normalizeMQTTBroker converts a configured host into a host:port dial address.
func normalizeMQTTBroker(host string) string {
	host = strings.TrimSpace(host)
	lower := asciiLower(host)
	if strings.HasPrefix(lower, "tcp://") {
		host = host[len("tcp://"):]
	} else if strings.HasPrefix(lower, "mqtt://") {
		host = host[len("mqtt://"):]
	}

	host = strings.TrimSuffix(host, "/")

	if host == "" {
		return ""
	}

	if !strings.Contains(host, ":") {
		host += ":1883"
	}

	return host
}

// mqttClientID derives a stable MQTT client ID from the scale MAC address.
func mqttClientID(deviceID string) string {
	suffix := make([]byte, 0, 12)
	for i := range len(deviceID) {
		c := deviceID[i]
		if c == ':' || c == '-' {
			continue
		}

		if c >= 'A' && c <= 'F' {
			c += 'a' - 'A'
		}

		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') {
			suffix = append(suffix, c)
		}
	}

	if len(suffix) > 12 {
		suffix = suffix[len(suffix)-12:]
	}

	if len(suffix) == 0 {
		return "medisana-esp32"
	}

	return "medisana-" + string(suffix)
}
