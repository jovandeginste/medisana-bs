// Package config loads the medisana-bs configuration from file, environment and flags.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/viper"
)

const (
	envPrefix   = "MEDISANA_BS"
	maxPersonID = 8
)

// Duration is a time.Duration that can be unmarshalled from strings like "30s".
type Duration struct {
	time.Duration
}

// UnmarshalText parses a duration string such as "30s" or "1m30s".
func (d *Duration) UnmarshalText(text []byte) error {
	duration, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", text, err)
	}

	d.Duration = duration

	return nil
}

// AsTimeDuration returns the duration as a time.Duration.
func (d Duration) AsTimeDuration() time.Duration {
	return d.Duration
}

// Config contains the configuration for the application.
type Config struct {
	Device       string                  `toml:"device"`
	ScanDuration Duration                `toml:"scanDuration"`
	DeviceID     string                  `toml:"deviceID"`
	Sub          Duration                `toml:"sub"`
	CSVDir       string                  `toml:"csvDir"`
	TimeOffset   int                     `toml:"timeOffset"`
	FakeIt       bool                    `toml:"fakeit"`
	People       map[string]PersonConfig `toml:"people"`
	Plugins      map[string]PluginConfig `toml:"plugins"`
}

// PersonConfig contains the static configuration of a person.
type PersonConfig struct {
	ID int `toml:"ID"`
}

// PluginConfig contains any possible plugin configuration.
type PluginConfig struct {
	Server        string                   `toml:"Server"`
	SenderName    string                   `toml:"SenderName"`
	SenderAddress string                   `toml:"SenderAddress"`
	TemplateFile  string                   `toml:"TemplateFile"`
	Subject       string                   `toml:"Subject"`
	Metrics       int                      `toml:"Metrics"`
	StartTLS      bool                     `toml:"StartTLS"`
	Recipients    map[string]MailRecipient `toml:"Recipients"`
	Dir           string                   `toml:"Dir"`
	Host          string                   `toml:"host"`
	Username      string                   `toml:"username"`
	Password      string                   `toml:"password"`
}

// MailRecipient contains a recipient name and a list of mail addresses.
type MailRecipient struct {
	Name    string   `toml:"Name"`
	Address []string `toml:"Address"`
}

// New returns a viper instance that reads overrides from flags and the environment.
// Viper is used for the flag and environment layers only: the configuration file itself
// is decoded with go-toml so that case-sensitive keys such as people's names survive.
func New() *viper.Viper {
	v := viper.New()

	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	return v
}

// Load reads the configuration file and applies flag and environment overrides from v.
func Load(path string, v *viper.Viper) (Config, error) {
	cfg := Config{
		Device:       "default",
		ScanDuration: Duration{30 * time.Second},
		Sub:          Duration{15 * time.Second},
		CSVDir:       "./csv",
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}

	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	if v != nil {
		if err := applyOverrides(v, &cfg); err != nil {
			return Config{}, err
		}
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

// Validate checks that the configuration can be used.
func (c Config) Validate() error {
	if !c.FakeIt && c.DeviceID == "" {
		return errors.New("deviceID is required")
	}

	if c.ScanDuration.AsTimeDuration() <= 0 {
		return errors.New("scanDuration must be positive")
	}

	if c.Sub.AsTimeDuration() < 0 {
		return errors.New("sub must not be negative")
	}

	if len(c.People) == 0 {
		return errors.New("no people configured")
	}

	seen := make(map[int]string, len(c.People))

	for name, person := range c.People {
		if person.ID < 1 || person.ID > maxPersonID {
			return fmt.Errorf("person %q: ID must be between 1 and %d", name, maxPersonID)
		}

		if other, exists := seen[person.ID]; exists {
			return fmt.Errorf("people %q and %q share ID %d", other, name, person.ID)
		}

		seen[person.ID] = name
	}

	if mail, ok := c.Plugins["mail"]; ok && mail.Metrics < 0 {
		return errors.New("mail Metrics must not be negative")
	}

	return nil
}

// applyOverrides lets explicitly set flags and environment variables win from the file.
func applyOverrides(v *viper.Viper, cfg *Config) error {
	if v.IsSet("device") {
		cfg.Device = v.GetString("device")
	}

	if v.IsSet("deviceid") {
		cfg.DeviceID = v.GetString("deviceid")
	}

	if v.IsSet("scanduration") {
		duration, err := parseDuration(v.GetString("scanduration"))
		if err != nil {
			return fmt.Errorf("scanDuration: %w", err)
		}

		cfg.ScanDuration = duration
	}

	if v.IsSet("sub") {
		duration, err := parseDuration(v.GetString("sub"))
		if err != nil {
			return fmt.Errorf("sub: %w", err)
		}

		cfg.Sub = duration
	}

	if v.IsSet("csvdir") {
		cfg.CSVDir = v.GetString("csvdir")
	}

	if v.IsSet("timeoffset") {
		cfg.TimeOffset = v.GetInt("timeoffset")
	}

	if v.IsSet("fakeit") {
		cfg.FakeIt = v.GetBool("fakeit")
	}

	return nil
}

func parseDuration(value string) (Duration, error) {
	var duration Duration

	if err := duration.UnmarshalText([]byte(value)); err != nil {
		return Duration{}, err
	}

	return duration, nil
}
