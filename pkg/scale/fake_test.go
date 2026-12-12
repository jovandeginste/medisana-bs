package scale

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

func TestFakeBluetooth(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	data := "1dd61f00fe5427240e00000000020900000000\n" +
		"6f5427240e021907caf04ef2bdf131f0000000\n"
	require.NoError(t, os.WriteFile(fakeDataFile, []byte(data), 0o600))

	plugin := &recordingPlugin{}

	cfg := config.Config{
		FakeIt: true,
		CSVDir: dir,
		People: map[string]config.PersonConfig{"Test": {ID: 2}},
		Plugins: map[string]config.PluginConfig{
			"fake-recording": {},
		},
	}

	plugins.Register("fake-recording", func(config.Config) plugins.Plugin { return plugin })

	synctest.Test(t, func(t *testing.T) {
		// The monitor's channels must be created inside the bubble for synctest
		// to recognize the goroutines as durably blocked.
		monitor := New(cfg, plugins.NewManager(cfg, testLogger()), testLogger())

		ctx, cancel := context.WithTimeout(t.Context(), 6500*time.Millisecond)
		defer cancel()

		require.NoError(t, monitor.Run(ctx))

		people := plugin.received()
		require.NotEmpty(t, people)
		assert.Equal(t, 2, people[0].Person)
		assert.NotEmpty(t, people[0].BodyMetrics)
	})
}

func TestFakeBluetoothWithoutData(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg := config.Config{FakeIt: true}

	monitor := New(cfg, plugins.NewManager(cfg, testLogger()), testLogger())

	require.Error(t, monitor.Run(t.Context()))
}
