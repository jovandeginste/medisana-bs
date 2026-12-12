package csv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
)

func TestParseData(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "nested", "csv")

	plugin := New(config.Config{
		Plugins: map[string]config.PluginConfig{"csv": {Dir: outDir}},
	})

	person := &model.PersonMetrics{
		Person:      2,
		Name:        "Jo",
		BodyMetrics: map[int]model.BodyMetric{},
	}
	person.ImportBodyMetrics(model.BodyMetrics{
		{Timestamp: 200, Weight: 82},
		{Timestamp: 100, Weight: 81},
	})

	require.NoError(t, plugin.ParseData(person))

	data, err := os.ReadFile(filepath.Join(outDir, "2.csv"))
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	require.Len(t, lines, 2)

	// Only the real file may remain; the temporary file is renamed.
	entries, err := os.ReadDir(outDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "2.csv", entries[0].Name())

	// Metrics are written in chronological order.
	assert.True(t, strings.HasPrefix(lines[0], "100,Jo,"), "first line: %s", lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "200,Jo,"), "second line: %s", lines[1])
}

func TestInitializeData(t *testing.T) {
	plugin := New(config.Config{})

	require.NoError(t, plugin.InitializeData(&model.PersonMetrics{}))
	assert.Equal(t, "CSV", plugin.Name())
}
