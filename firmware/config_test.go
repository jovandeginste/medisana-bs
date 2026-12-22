package main

import (
	"strings"
	"testing"
)

func validTestConfig() Config {
	cfg := DefaultConfig()
	cfg.WiFiSSID = "TestNet"
	cfg.WiFiPassword = "secret123"
	cfg.DeviceID = "AA:BB:CC:DD:EE:FF"
	cfg.TimeOffset = 1262304000
	cfg.MQTTHost = "tcp://192.168.0.4:1883"
	cfg.MQTTUsername = "hass"
	cfg.MQTTPassword = "pass"
	cfg.People[0] = "Leen"
	cfg.People[1] = "Jo"

	return cfg
}

func TestParseConfigRoundTrip(t *testing.T) {
	cfg := validTestConfig()
	cfg.People[7] = "Test"

	data := FormatConfig(cfg)
	parsed, err := ParseConfig(data)
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}

	if parsed != cfg {
		t.Fatalf("round trip mismatch:\ngot  %+v\nwant %+v", parsed, cfg)
	}
}

func TestParseConfigDefaults(t *testing.T) {
	parsed, err := ParseConfig([]byte("# comment\n\n"))
	if err == nil {
		t.Fatal("expected validation error for empty config")
	}

	if parsed.WiFiSSID != "" || parsed.Device != defaultDeviceName || parsed.NTPHost != defaultNTPHost {
		t.Fatalf("unexpected defaults: %+v", parsed)
	}
}

func TestParseConfigErrors(t *testing.T) {
	cases := []string{
		"not a key value line",
		"wifiSSID = x\nwifiPassword = y\nunknownKey = z\ndeviceID = AA:BB:CC:DD:EE:FF",
		"wifiSSID = x\ndeviceID = nope",
		"wifiSSID = x\ndeviceID = AA:BB:CC:DD:EE:FF\ntimeOffset = abc",
		"wifiSSID = x\ndeviceID = AA:BB:CC:DD:EE:FF\ntimeOffset = -1",
		"wifiSSID = x\ndeviceID = AA:BB:CC:DD:EE:FF\nperson9 = Nine",
		"wifiSSID = x\ndeviceID = AA:BB:CC:DD:EE:FF\nperson1 = bad\nname",
	}

	for _, input := range cases {
		if _, err := ParseConfig([]byte(input)); err == nil {
			t.Errorf("ParseConfig(%q) succeeded, want error", input)
		}
	}
}

func TestValidateConfig(t *testing.T) {
	if err := validTestConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []func(*Config){
		func(c *Config) { c.WiFiSSID = "" },
		func(c *Config) { c.WiFiSSID = strings.Repeat("a", maxSSIDLen+1) },
		func(c *Config) { c.WiFiPassword = strings.Repeat("a", maxWiFiPassLen+1) },
		func(c *Config) { c.Device = "" },
		func(c *Config) { c.DeviceID = "AA:BB:CC:DD:EE" },
		func(c *Config) { c.DeviceID = "AA:BB:CC:DD:EE:FG" },
		func(c *Config) { c.TimeOffset = -5 },
		func(c *Config) { c.TimeOffset = 2147483647 },
		func(c *Config) { c.NTPHost = "" },
		func(c *Config) { c.People[0] = strings.Repeat("a", maxPersonName+1) },
		func(c *Config) { c.People[0] = "bad\nname" },
		func(c *Config) { c.MQTTPassword = "bad\x00pass" },
	}

	for i, mutate := range cases {
		cfg := validTestConfig()
		mutate(&cfg)

		if err := cfg.Validate(); err == nil {
			t.Errorf("case %d: invalid config accepted", i)
		}
	}
}

func TestPersonName(t *testing.T) {
	cfg := validTestConfig()

	if got := cfg.PersonName(1); got != "Leen" {
		t.Errorf("person 1 = %q", got)
	}

	if got := cfg.PersonName(3); got != "Person 3" {
		t.Errorf("person 3 = %q", got)
	}

	if got := cfg.PersonName(0); got != "" {
		t.Errorf("person 0 = %q, want empty", got)
	}

	if got := cfg.PersonName(9); got != "" {
		t.Errorf("person 9 = %q, want empty", got)
	}
}

func TestParsePortalForm(t *testing.T) {
	base := DefaultConfig()
	body := []byte("wifiSSID=My+WiFi&wifiPassword=p%40ss%26word&device=bs410&deviceID=AA%3ABB%3ACC%3ADD%3AEE%3AFF&timeOffset=1262304000&mqttHost=tcp%3A%2F%2F192.168.0.4%3A1883&mqttUsername=hass&mqttPassword=se%2Fcret&ntpHost=pool.ntp.org&person1=Leen&person2=&person8=Test")

	cfg, err := ParsePortalForm(base, body)
	if err != nil {
		t.Fatalf("ParsePortalForm: %v", err)
	}

	if cfg.WiFiSSID != "My WiFi" || cfg.WiFiPassword != "p@ss&word" {
		t.Fatalf("unexpected WiFi fields: %+v", cfg)
	}

	if cfg.Device != "bs410" || cfg.DeviceID != "AA:BB:CC:DD:EE:FF" || cfg.TimeOffset != 1262304000 {
		t.Fatalf("unexpected scale fields: %+v", cfg)
	}

	if cfg.MQTTHost != "tcp://192.168.0.4:1883" || cfg.MQTTUsername != "hass" || cfg.MQTTPassword != "se/cret" {
		t.Fatalf("unexpected MQTT fields: %+v", cfg)
	}

	if cfg.People[0] != "Leen" || cfg.People[1] != "" || cfg.People[7] != "Test" {
		t.Fatalf("unexpected people: %+v", cfg.People)
	}

	if _, err := ParsePortalForm(base, []byte("wifiSSID=x&deviceID=bad")); err == nil {
		t.Fatal("expected validation error")
	}

	if _, err := ParsePortalForm(base, []byte("wifiSSID=%zz")); err == nil {
		t.Fatal("expected percent decoding error")
	}

	if _, err := ParsePortalForm(base, []byte("wifiSSID=x&timeOffset=nope&deviceID=AA:BB:CC:DD:EE:FF")); err == nil {
		t.Fatal("expected timeOffset error")
	}

	if _, err := ParsePortalForm(base, []byte("wifiSSID=x&person9=Nine&deviceID=AA:BB:CC:DD:EE:FF")); err == nil {
		t.Fatal("expected unknown person error")
	}
}

func TestEscapeHTML(t *testing.T) {
	if got := escapeHTML(`<a href="x">&'`); got != "&lt;a href=&quot;x&quot;&gt;&amp;&#39;" {
		t.Fatalf("escapeHTML = %q", got)
	}
}
