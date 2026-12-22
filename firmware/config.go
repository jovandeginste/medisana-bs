package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	maxPersonID       = 8
	defaultDeviceName = "default"
	defaultNTPHost    = "pool.ntp.org"
	setupAPSSID       = "medisana-bs-setup"
	setupAPPassword   = "medisana-bs"
	configPath        = "config.txt"
	forceAPPath       = "force_ap"
	maxConfigBytes    = 1536
	maxFormBytes      = 2048
)

const (
	maxSSIDLen     = 32
	maxWiFiPassLen = 64
	maxMqttHostLen = 128
	maxCredLen     = 128
	maxNTPHostLen  = 64
	maxDeviceLen   = 32
	maxPersonName  = 31
)

// Config is the runtime configuration of the ESP32 firmware.
type Config struct {
	WiFiSSID     string
	WiFiPassword string
	Device       string
	DeviceID     string
	TimeOffset   int64
	MQTTHost     string
	MQTTUsername string
	MQTTPassword string
	NTPHost      string
	People       [maxPersonID]string
}

// DefaultConfig returns the configuration used on a fresh device.
func DefaultConfig() Config {
	return Config{
		Device:  defaultDeviceName,
		NTPHost: defaultNTPHost,
	}
}

// PersonName returns the configured name for a person ID, or a default name.
// It returns an empty string for IDs outside 1..maxPersonID.
func (c Config) PersonName(id int) string {
	if id < 1 || id > maxPersonID {
		return ""
	}

	if name := c.People[id-1]; name != "" {
		return name
	}

	return "Person " + strconv.Itoa(id)
}

// Validate checks that the configuration can be used.
func (c Config) Validate() error {
	if strings.TrimSpace(c.WiFiSSID) == "" {
		return errors.New("WiFi SSID is required")
	}

	if len(c.WiFiSSID) > maxSSIDLen {
		return fmt.Errorf("WiFi SSID must be at most %d bytes", maxSSIDLen)
	}

	if len(c.WiFiPassword) > maxWiFiPassLen {
		return fmt.Errorf("WiFi password must be at most %d bytes", maxWiFiPassLen)
	}

	if c.Device == "" {
		return errors.New("device name is required")
	}

	if len(c.Device) > maxDeviceLen {
		return fmt.Errorf("device name must be at most %d bytes", maxDeviceLen)
	}

	if !validMAC(c.DeviceID) {
		return errors.New("scale address must look like AA:BB:CC:DD:EE:FF")
	}

	if c.TimeOffset < 0 || c.TimeOffset >= math.MaxInt32 {
		return errors.New("time offset must be between 0 and 2147483646")
	}

	if len(c.MQTTHost) > maxMqttHostLen {
		return fmt.Errorf("MQTT host must be at most %d bytes", maxMqttHostLen)
	}

	if len(c.MQTTUsername) > maxCredLen || len(c.MQTTPassword) > maxCredLen {
		return fmt.Errorf("MQTT credentials must be at most %d bytes", maxCredLen)
	}

	if len(c.NTPHost) > maxNTPHostLen {
		return fmt.Errorf("NTP host must be at most %d bytes", maxNTPHostLen)
	}

	if strings.TrimSpace(c.NTPHost) == "" {
		return errors.New("NTP host is required")
	}

	for i, name := range c.People {
		if len(name) > maxPersonName {
			return fmt.Errorf("person %d name must be at most %d bytes", i+1, maxPersonName)
		}

		if hasControlChars(name) {
			return fmt.Errorf("person %d name contains control characters", i+1)
		}
	}

	for _, value := range []string{
		c.WiFiSSID, c.WiFiPassword, c.Device, c.DeviceID, c.MQTTHost,
		c.MQTTUsername, c.MQTTPassword, c.NTPHost,
	} {
		if hasControlChars(value) {
			return errors.New("configuration values must not contain control characters")
		}
	}

	return nil
}

func hasControlChars(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}

	return false
}

func validMAC(s string) bool {
	if len(s) != 17 {
		return false
	}

	for i := range len(s) {
		c := s[i]
		if i%3 == 2 {
			if c != ':' && c != '-' {
				return false
			}

			continue
		}

		if !isHex(c) {
			return false
		}
	}

	return true
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ParseConfig parses the simple key = value configuration file.
func ParseConfig(data []byte) (Config, error) {
	cfg := DefaultConfig()
	lines := strings.Split(string(data), "\n")

	for lineNo, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return Config{}, fmt.Errorf("line %d: expected key = value", lineNo+1)
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		if err := cfg.setField(key, value); err != nil {
			return Config{}, fmt.Errorf("line %d: %w", lineNo+1, err)
		}
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (c *Config) setField(key, value string) error {
	switch key {
	case "wifiSSID":
		c.WiFiSSID = value
	case "wifiPassword":
		c.WiFiPassword = value
	case "device":
		c.Device = value
	case "deviceID":
		c.DeviceID = value
	case "timeOffset":
		offset, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid timeOffset %q", value)
		}

		c.TimeOffset = offset
	case "mqttHost":
		c.MQTTHost = value
	case "mqttUsername":
		c.MQTTUsername = value
	case "mqttPassword":
		c.MQTTPassword = value
	case "ntpHost":
		c.NTPHost = value
	default:
		if strings.HasPrefix(key, "person") {
			id, err := strconv.Atoi(strings.TrimPrefix(key, "person"))
			if err == nil && id >= 1 && id <= maxPersonID {
				c.People[id-1] = value

				return nil
			}
		}

		return fmt.Errorf("unknown key %q", key)
	}

	return nil
}

// FormatConfig serializes the configuration file.
func FormatConfig(c Config) []byte {
	var b strings.Builder

	b.WriteString("# medisana-bs ESP32 configuration\n")
	fmt.Fprintf(&b, "wifiSSID = %s\n", c.WiFiSSID)
	fmt.Fprintf(&b, "wifiPassword = %s\n", c.WiFiPassword)
	fmt.Fprintf(&b, "device = %s\n", c.Device)
	fmt.Fprintf(&b, "deviceID = %s\n", c.DeviceID)
	fmt.Fprintf(&b, "timeOffset = %d\n", c.TimeOffset)
	fmt.Fprintf(&b, "mqttHost = %s\n", c.MQTTHost)
	fmt.Fprintf(&b, "mqttUsername = %s\n", c.MQTTUsername)
	fmt.Fprintf(&b, "mqttPassword = %s\n", c.MQTTPassword)
	fmt.Fprintf(&b, "ntpHost = %s\n", c.NTPHost)

	for i, name := range c.People {
		fmt.Fprintf(&b, "person%d = %s\n", i+1, name)
	}

	return []byte(b.String())
}

// ParsePortalForm applies an urlencoded form body on top of base.
func ParsePortalForm(base Config, body []byte) (Config, error) {
	cfg := base

	for len(body) > 0 {
		var pair []byte

		if i := indexByte(body, '&'); i >= 0 {
			pair, body = body[:i], body[i+1:]
		} else {
			pair, body = body, nil
		}

		if len(pair) == 0 {
			continue
		}

		rawKey, rawValue, _ := cutByte(pair, '=')
		key, err := decodeFormValue(rawKey)
		if err != nil {
			return Config{}, fmt.Errorf("invalid form key: %w", err)
		}

		value, err := decodeFormValue(rawValue)
		if err != nil {
			return Config{}, fmt.Errorf("invalid value for %q: %w", key, err)
		}

		switch key {
		case "wifiSSID":
			cfg.WiFiSSID = value
		case "wifiPassword":
			cfg.WiFiPassword = value
		case "device":
			cfg.Device = value
		case "deviceID":
			cfg.DeviceID = value
		case "timeOffset":
			offset, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil {
				return Config{}, fmt.Errorf("invalid timeOffset %q", value)
			}

			cfg.TimeOffset = offset
		case "mqttHost":
			cfg.MQTTHost = value
		case "mqttUsername":
			cfg.MQTTUsername = value
		case "mqttPassword":
			cfg.MQTTPassword = value
		case "ntpHost":
			cfg.NTPHost = value
		case "":
			continue
		default:
			if strings.HasPrefix(key, "person") {
				id, err := strconv.Atoi(strings.TrimPrefix(key, "person"))
				if err != nil || id < 1 || id > maxPersonID {
					return Config{}, fmt.Errorf("unknown field %q", key)
				}

				cfg.People[id-1] = strings.TrimSpace(value)
			}
		}
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func indexByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}

	return -1
}

func cutByte(b []byte, c byte) ([]byte, []byte, bool) {
	i := indexByte(b, c)
	if i < 0 {
		return b, nil, false
	}

	return b[:i], b[i+1:], true
}

func decodeFormValue(src []byte) (string, error) {
	dst := make([]byte, 0, len(src))

	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '+':
			dst = append(dst, ' ')
		case '%':
			if i+2 >= len(src) {
				return "", errors.New("truncated percent escape")
			}

			hi, ok := hexNibble(src[i+1])
			if !ok {
				return "", errors.New("invalid percent escape")
			}

			lo, ok := hexNibble(src[i+2])
			if !ok {
				return "", errors.New("invalid percent escape")
			}

			dst = append(dst, hi<<4|lo)
			i += 2
		default:
			dst = append(dst, src[i])
		}
	}

	return string(dst), nil
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func escapeHTML(s string) string {
	var b strings.Builder

	for i := range len(s) {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteByte(s[i])
		}
	}

	return b.String()
}
