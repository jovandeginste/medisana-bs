package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
)

const (
	weightPayload = "1dd61f00fe5427240e00000000020900000000"
	bodyPayload   = "6f5427240e021907caf04ef2bdf131f0000000"
	personPayload = "8400020001286e0003"
)

func execute(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()

	cmd := newRootCommand()

	var out bytes.Buffer

	cmd.SetOut(&out)
	cmd.SetErr(&out)

	if stdin != "" {
		cmd.SetIn(strings.NewReader(stdin))
	}

	cmd.SetArgs(args)

	err := cmd.Execute()

	return out.String(), err
}

func TestFlagOverrides(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(configFile, []byte(`
device = "bs410"
deviceID = "11:22:33:44:55:66"
scanDuration = "30s"
sub = "15s"
csvDir = "./csv"
timeOffset = 0
fakeit = false

[people.Test]
ID = 2
`), 0o600))

	cmd := newRootCommand()
	require.NoError(t, cmd.ParseFlags([]string{
		"--device", "other-device",
		"--device-id", "AA:BB:CC:DD:EE:FF",
		"--scan-duration", "45s",
		"--sub", "10s",
		"--csv-dir", "/tmp/override",
		"--time-offset", "42",
		"--fakeit",
	}))

	v, err := newViper(cmd)
	require.NoError(t, err)

	cfg, err := config.Load(configFile, v)
	require.NoError(t, err)

	assert.Equal(t, "other-device", cfg.Device)
	assert.Equal(t, "AA:BB:CC:DD:EE:FF", cfg.DeviceID)
	assert.Equal(t, 45*time.Second, cfg.ScanDuration.AsTimeDuration())
	assert.Equal(t, 10*time.Second, cfg.Sub.AsTimeDuration())
	assert.Equal(t, "/tmp/override", cfg.CSVDir)
	assert.Equal(t, 42, cfg.TimeOffset)
	assert.True(t, cfg.FakeIt)
}

func TestDecodeArguments(t *testing.T) {
	out, err := execute(t, "", "decode", weightPayload, bodyPayload, personPayload)
	require.NoError(t, err)

	assert.Contains(t, out, `"weight": 81.5`)
	assert.Contains(t, out, `"kcal": 1817`)
	assert.Contains(t, out, `"gender": "male"`)
}

func TestDecodeStdin(t *testing.T) {
	out, err := execute(t, weightPayload+"\n\n"+bodyPayload+"\n", "decode")
	require.NoError(t, err)

	assert.Contains(t, out, `"weight": 81.5`)
	assert.Contains(t, out, `"muscle": 44.5`)
}

func TestDecodeWithTimeOffset(t *testing.T) {
	out, err := execute(t, "", "decode", "--time-offset", "1262304000", bodyPayload)
	require.NoError(t, err)

	assert.Contains(t, out, `"timestamp": 1499554388`)
}

func TestDecodeInvalidHex(t *testing.T) {
	_, err := execute(t, "", "decode", "not-hex")
	require.Error(t, err)
}

func TestDecodeInvalidPayload(t *testing.T) {
	_, err := execute(t, "", "decode", "ff")
	require.Error(t, err)
}

func TestDecodeScannerError(t *testing.T) {
	_, err := execute(t, strings.Repeat("a", 70_000), "decode")
	require.Error(t, err)
}

func TestInvalidLogLevel(t *testing.T) {
	_, err := execute(t, "", "--log-level", "nonsense")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid log level")
}

func TestMissingConfig(t *testing.T) {
	_, err := execute(t, "", "--config", filepath.Join(t.TempDir(), "missing.toml"))
	require.Error(t, err)
}

func TestInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("[not valid"), 0o600))

	_, err := execute(t, "", "--config", path)
	require.Error(t, err)
}

func TestRunFakeIt(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	require.NoError(t, os.WriteFile("testdata", []byte(weightPayload+"\n"), 0o600))

	configFile := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(configFile, []byte(`
device = "bs410"
deviceID = "AA:BB:CC:DD:EE:FF"
fakeit = true
csvDir = "`+dir+`"

[people.Test]
ID = 2
`), 0o600))

	cmd := newRootCommand()

	var out bytes.Buffer

	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--config", configFile})

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	cmd.SetContext(ctx)

	require.NoError(t, cmd.Execute())
}

func TestRunFakeItWithoutData(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	configFile := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(configFile, []byte(`
deviceID = "AA:BB:CC:DD:EE:FF"
fakeit = true

[people.Test]
ID = 2
`), 0o600))

	_, err := execute(t, "", "--config", configFile)
	require.Error(t, err)
}

func TestSetupLogger(t *testing.T) {
	require.NoError(t, setupLogger("debug"))
	require.Error(t, setupLogger("verbose"))
}
