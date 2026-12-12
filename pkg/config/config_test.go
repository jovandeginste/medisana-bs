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
	cfg, err := config.Load(writeConfig(t, `device = "bs410"`), config.New())
	require.NoError(t, err)

	assert.Equal(t, 30*time.Second, cfg.ScanDuration.AsTimeDuration())
	assert.Equal(t, 15*time.Second, cfg.Sub.AsTimeDuration())
	assert.Equal(t, "./csv", cfg.CSVDir)
	assert.Equal(t, 0, cfg.TimeOffset)
	assert.False(t, cfg.FakeIt)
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
