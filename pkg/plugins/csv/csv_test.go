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

const pluginName = "csv"

func TestParseData(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "nested", "csv")

	plugin := New(config.Config{
		Plugins: map[string]config.PluginConfig{pluginName: {Dir: outDir}},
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

func TestParseDataMkdirError(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	plugin := New(config.Config{
		Plugins: map[string]config.PluginConfig{pluginName: {Dir: filepath.Join(blocker, "sub")}},
	})

	require.Error(t, plugin.ParseData(personForCSV()))
}

func TestParseDataCreateTempError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}

	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o500))

	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Logf("restore permissions: %v", err)
		}
	})

	plugin := New(config.Config{
		Plugins: map[string]config.PluginConfig{pluginName: {Dir: dir}},
	})

	require.Error(t, plugin.ParseData(personForCSV()))
}

func TestParseDataRenameError(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "2.csv"), 0o700))

	plugin := New(config.Config{
		Plugins: map[string]config.PluginConfig{pluginName: {Dir: dir}},
	})

	require.Error(t, plugin.ParseData(personForCSV()))
}

func personForCSV() *model.PersonMetrics {
	person := &model.PersonMetrics{
		Person:      2,
		Name:        "Jo",
		BodyMetrics: map[int]model.BodyMetric{},
	}
	person.ImportBodyMetrics(model.BodyMetrics{{Timestamp: 100, Weight: 81}})

	return person
}
