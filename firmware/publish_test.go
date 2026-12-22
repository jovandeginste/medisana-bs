package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestTopicsAndIdentifier(t *testing.T) {
	if got := personIdentifier("BS410", 2); got != "bs410_person_2" {
		t.Errorf("identifier = %q", got)
	}

	if got := discoveryTopic("bs410_person_2", "weight"); got != "homeassistant/sensor/bs410_person_2/weight/config" {
		t.Errorf("discovery topic = %q", got)
	}

	if got := stateTopic("bs410_person_2"); got != "homeassistant/sensor/bs410_person_2/state" {
		t.Errorf("state topic = %q", got)
	}
}

func TestNormalizeMQTTBroker(t *testing.T) {
	cases := map[string]string{
		"tcp://192.168.0.4:1883":    "192.168.0.4:1883",
		" TCP://broker.local ":      "broker.local:1883",
		"mqtt://broker.local:1884/": "broker.local:1884",
		"broker.local:1883":         "broker.local:1883",
		"":                          "",
	}

	for input, want := range cases {
		if got := normalizeMQTTBroker(input); got != want {
			t.Errorf("normalizeMQTTBroker(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMQTTClientID(t *testing.T) {
	if got := mqttClientID("AA:BB:CC:DD:EE:FF"); got != "medisana-aabbccddeeff" {
		t.Errorf("client id = %q", got)
	}

	if got := mqttClientID(""); got != "medisana-esp32" {
		t.Errorf("empty client id = %q", got)
	}

	if len(mqttClientID("ff:ff:ff:ff:ff:ff:ff:ff:ff")) > 23 {
		t.Error("client id too long")
	}
}

func TestFormatTimestamp(t *testing.T) {
	if got := formatTimestamp(0); got != "1970-01-01T00:00:00Z" {
		t.Errorf("epoch = %q", got)
	}

	// 237250388 + 1262304000 = 1499554388
	if got := formatTimestamp(1499554388); got != "2017-07-08T22:53:08Z" {
		t.Errorf("formatted = %q", got)
	}
}

type expectedBodyMetric struct {
	Name      string  `json:"name"`
	Timestamp string  `json:"timestamp"`
	Weight    float32 `json:"weight"`
	Fat       float32 `json:"fat"`
	Muscle    float32 `json:"muscle"`
	Bone      float32 `json:"bone"`
	Tbw       float32 `json:"tbw"`
	Kcal      int     `json:"kcal"`
	Bmi       float32 `json:"bmi"`
}

func decodeJSON(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("invalid JSON %q: %v", data, err)
	}

	return out
}

func TestBuildStatePayloadMatchesHostModel(t *testing.T) {
	metric := BodyMetric{
		Timestamp: 1499554388,
		Name:      `Jo "test"`,
		Weight:    81.5,
		Fat:       20.2,
		Muscle:    44.5,
		Bone:      4.9,
		Tbw:       59,
		Kcal:      1817,
		Bmi:       25.154321,
	}

	gotBytes := buildStatePayload(metric)
	wantBytes, err := json.Marshal(expectedBodyMetric{
		Name:      metric.Name,
		Timestamp: formatTimestamp(metric.Timestamp),
		Weight:    metric.Weight,
		Fat:       metric.Fat,
		Muscle:    metric.Muscle,
		Bone:      metric.Bone,
		Tbw:       metric.Tbw,
		Kcal:      metric.Kcal,
		Bmi:       metric.Bmi,
	})
	if err != nil {
		t.Fatalf("marshal expected: %v", err)
	}

	got := decodeJSON(t, gotBytes)
	want := decodeJSON(t, wantBytes)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("payload mismatch:\ngot  %s\nwant %s", gotBytes, wantBytes)
	}
}

func TestBuildDiscoveryPayload(t *testing.T) {
	weight := haMeasurements[1]
	got := decodeJSON(t, buildDiscoveryPayload("bs410", 2, weight))

	if got["name"] != "Weight" || got["unit_of_measurement"] != "kg" || got["device_class"] != "weight" || got["state_class"] != "measurement" {
		t.Fatalf("unexpected payload: %+v", got)
	}

	if got["value_template"] != "{{ value_json.weight }}" || got["icon"] != "mdi:scale-bathroom" {
		t.Fatalf("unexpected template/icon: %+v", got)
	}

	if got["object_id"] != "bs410_person_2_weight" || got["unique_id"] != "bs410_person_2_weight" {
		t.Fatalf("unexpected ids: %+v", got)
	}

	if got["state_topic"] != "homeassistant/sensor/bs410_person_2/state" {
		t.Fatalf("unexpected state topic: %+v", got)
	}

	device, ok := got["device"].(map[string]any)
	if !ok {
		t.Fatalf("missing device: %+v", got)
	}

	if device["mdl"] != "bs410" || device["name"] != "bs410_person_2" || device["mf"] != "Medisana" {
		t.Fatalf("unexpected device: %+v", device)
	}

	if ids, ok := device["identifiers"].([]any); !ok || len(ids) != 1 || ids[0] != "bs410_person_2" {
		t.Fatalf("unexpected identifiers: %+v", device)
	}

	// The name sensor has no unit and empty state/device class fields omitted.
	name := decodeJSON(t, buildDiscoveryPayload("bs410", 2, haMeasurements[0]))
	for _, field := range []string{"unit_of_measurement", "state_class", "device_class"} {
		if _, exists := name[field]; exists {
			t.Errorf("field %q should be omitted: %+v", field, name)
		}
	}

	// All measurements must produce valid JSON.
	for _, m := range haMeasurements {
		if err := json.Valid(buildDiscoveryPayload("bs410", 1, m)); !err {
			t.Errorf("invalid discovery JSON for %q", m.HAValue)
		}
	}
}
