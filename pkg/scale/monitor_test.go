package scale

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestInitPersonsFailsOnBrokenCSV(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1.csv"), []byte("garbage\n"), 0o600))

	cfg := config.Config{
		CSVDir: dir,
		People: map[string]config.PersonConfig{"Test": {ID: 1}},
	}

	manager, err := plugins.NewManager(cfg, testLogger())
	require.NoError(t, err)

	monitor := New(cfg, manager, testLogger())

	require.Error(t, monitor.initPersons())
}

func TestUpdatePersonRecalculatesBMI(t *testing.T) {
	cfg := config.Config{}
	manager, err := plugins.NewManager(cfg, testLogger())
	require.NoError(t, err)

	monitor := New(cfg, manager, testLogger())
	monitor.persons[1] = &model.PersonMetrics{Person: 1, BodyMetrics: map[int]model.BodyMetric{}}

	monitor.updateWeight(model.Weight{Valid: true, Person: 1, Timestamp: 100, Weight: 70})
	assert.Zero(t, monitor.persons[1].BodyMetrics[100].Bmi)

	monitor.updatePerson(model.Person{Valid: true, Person: 1, Size: 175})

	assert.InDelta(t, 22.86, monitor.persons[1].BodyMetrics[100].Bmi, 0.01)
}
