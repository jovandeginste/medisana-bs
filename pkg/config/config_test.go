package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
)

const testConfig = `device = "bs410"
scanDuration = "45s"
deviceID = "F4:B8:5E:C7:3A:7E"
sub = "20s"
csvDir = "/tmp/measurements"
timeOffset = 1262304000
fakeit = true

[people]
[people.Leen]
ID = 1
[people.Jo]
ID = 2

[plugins]
[plugins.csv]
Dir = "./out"

[plugins.mail]
Server = "localhost:25"
SenderName = "The scale"
SenderAddress = "scale@example.com"
Subject = "New data"
Metrics = 5
[plugins.mail.Recipients.1]
Name = "Leen"
Address = ["leen@example.com", "other@example.com"]

[plugins.mqtt]
host = "tcp://localhost:1883"
username = "hass"
password = "secret"
`

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestLoad(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, testConfig), config.New())
	require.NoError(t, err)

	assert.Equal(t, "bs410", cfg.Device)
	assert.Equal(t, "F4:B8:5E:C7:3A:7E", cfg.DeviceID)
	assert.Equal(t, 45*time.Second, cfg.ScanDuration.AsTimeDuration())
	assert.Equal(t, 20*time.Second, cfg.Sub.AsTimeDuration())
	assert.Equal(t, "/tmp/measurements", cfg.CSVDir)
	assert.Equal(t, 1262304000, cfg.TimeOffset)
	assert.True(t, cfg.FakeIt)

	// Person names are case-sensitive configuration keys.
	assert.Equal(t, 1, cfg.People["Leen"].ID)
	assert.Equal(t, 2, cfg.People["Jo"].ID)

	assert.Equal(t, "./out", cfg.Plugins["csv"].Dir)

	mail := cfg.Plugins["mail"]
	assert.Equal(t, "localhost:25", mail.Server)
	assert.Equal(t, "The scale", mail.SenderName)
	assert.Equal(t, 5, mail.Metrics)
	assert.Equal(t, "Leen", mail.Recipients["1"].Name)
	assert.Equal(t, []string{"leen@example.com", "other@example.com"}, mail.Recipients["1"].Address)

	mqtt := cfg.Plugins["mqtt"]
	assert.Equal(t, "tcp://localhost:1883", mqtt.Host)
	assert.Equal(t, "hass", mqtt.Username)
	assert.Equal(t, "secret", mqtt.Password)
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "device = \"bs410\"\ndeviceID = \"AA:BB:CC:DD:EE:FF\"\n\n[people.Test]\nID = 1\n"), config.New())
	require.NoError(t, err)

	assert.Equal(t, 30*time.Second, cfg.ScanDuration.AsTimeDuration())
	assert.Equal(t, 15*time.Second, cfg.Sub.AsTimeDuration())
	assert.Equal(t, "./csv", cfg.CSVDir)
	assert.Equal(t, 0, cfg.TimeOffset)
	assert.False(t, cfg.FakeIt)
}

func TestLoadRejectsInvalidConfig(t *testing.T) {
	_, err := config.Load(writeConfig(t, `device = "bs410"`), config.New())
	require.Error(t, err)
}

func TestLoadInvalidDuration(t *testing.T) {
	_, err := config.Load(writeConfig(t, `scanDuration = "soon"`), config.New())
	require.Error(t, err)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "missing.toml"), config.New())
	require.Error(t, err)
}

func TestFlagOverrides(t *testing.T) {
	v := config.New()
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.String("device", "", "")
	flags.Bool("fakeit", false, "")
	require.NoError(t, flags.Set("device", "override"))
	require.NoError(t, flags.Set("fakeit", "false"))
	require.NoError(t, v.BindPFlags(flags))

	cfg, err := config.Load(writeConfig(t, testConfig), v)
	require.NoError(t, err)

	assert.Equal(t, "override", cfg.Device)
	assert.False(t, cfg.FakeIt)
	// Values without an override come from the file.
	assert.Equal(t, "F4:B8:5E:C7:3A:7E", cfg.DeviceID)
}

func TestEnvironmentOverrides(t *testing.T) {
	t.Setenv("MEDISANA_BS_DEVICEID", "AA:BB:CC:DD:EE:FF")
	t.Setenv("MEDISANA_BS_SCANDURATION", "5s")

	cfg, err := config.Load(writeConfig(t, testConfig), config.New())
	require.NoError(t, err)

	assert.Equal(t, "AA:BB:CC:DD:EE:FF", cfg.DeviceID)
	assert.Equal(t, 5*time.Second, cfg.ScanDuration.AsTimeDuration())
}

func TestValidate(t *testing.T) {
	valid := config.Config{
		DeviceID:     "AA:BB:CC:DD:EE:FF",
		ScanDuration: config.Duration{Duration: 30 * time.Second},
		Sub:          config.Duration{Duration: 15 * time.Second},
		People:       map[string]config.PersonConfig{"Leen": {ID: 1}},
	}
	require.NoError(t, valid.Validate())

	tests := []struct {
		name   string
		mutate func(*config.Config)
		want   string
	}{
		{"missing device ID", func(c *config.Config) { c.DeviceID = "" }, "deviceID"},
		{"fake without device ID", func(c *config.Config) { c.DeviceID = ""; c.FakeIt = true }, ""},
		{"zero scan duration", func(c *config.Config) { c.ScanDuration = config.Duration{} }, "scanDuration"},
		{"negative sub", func(c *config.Config) { c.Sub = config.Duration{Duration: -time.Second} }, "sub"},
		{"no people", func(c *config.Config) { c.People = nil }, "people"},
		{"bad person ID", func(c *config.Config) {
			c.People = map[string]config.PersonConfig{"X": {ID: 9}}
		}, "ID must be between"},
		{"duplicate person ID", func(c *config.Config) {
			c.People = map[string]config.PersonConfig{"A": {ID: 1}, "B": {ID: 1}}
		}, "share ID"},
		{"negative mail metrics", func(c *config.Config) {
			c.Plugins = map[string]config.PluginConfig{"mail": {Metrics: -1}}
		}, "Metrics"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)

			err := cfg.Validate()
			if tt.want == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestEnvironmentInvalidScanDuration(t *testing.T) {
	t.Setenv("MEDISANA_BS_SCANDURATION", "soon")

	_, err := config.Load(writeConfig(t, testConfig), config.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "scanDuration")
}

func TestEnvironmentOverridesMore(t *testing.T) {
	t.Setenv("MEDISANA_BS_DEVICE", "other-device")
	t.Setenv("MEDISANA_BS_CSVDIR", "/tmp/env-csv")
	t.Setenv("MEDISANA_BS_TIMEOFFSET", "7")
	t.Setenv("MEDISANA_BS_SUB", "3s")

	cfg, err := config.Load(writeConfig(t, testConfig), config.New())
	require.NoError(t, err)

	assert.Equal(t, "other-device", cfg.Device)
	assert.Equal(t, "/tmp/env-csv", cfg.CSVDir)
	assert.Equal(t, 7, cfg.TimeOffset)
	assert.Equal(t, 3*time.Second, cfg.Sub.AsTimeDuration())
}

func TestEnvironmentInvalidDuration(t *testing.T) {
	t.Setenv("MEDISANA_BS_SUB", "later")

	_, err := config.Load(writeConfig(t, testConfig), config.New())
	require.Error(t, err)
}
