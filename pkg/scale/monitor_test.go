package scale

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestMonitor(t *testing.T, name string, factory plugins.Factory) *Monitor {
	t.Helper()

	cfg := config.Config{}

	if factory != nil {
		plugins.Register(name, factory)

		cfg.Plugins = map[string]config.PluginConfig{name: {}}
	}

	return New(cfg, plugins.NewManager(cfg, testLogger()), testLogger())
}

func TestInitPersonsFailsOnBrokenCSV(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1.csv"), []byte("garbage\n"), 0o600))

	cfg := config.Config{
		CSVDir: dir,
		People: map[string]config.PersonConfig{"Test": {ID: 1}},
	}

	manager := plugins.NewManager(cfg, testLogger())

	monitor := New(cfg, manager, testLogger())

	require.Error(t, monitor.initPersons())
}

func TestUpdatePersonRecalculatesBMI(t *testing.T) {
	cfg := config.Config{}
	manager := plugins.NewManager(cfg, testLogger())

	monitor := New(cfg, manager, testLogger())
	monitor.persons[1] = &model.PersonMetrics{Person: 1, BodyMetrics: map[int]model.BodyMetric{}}

	monitor.updateWeight(model.Weight{Valid: true, Person: 1, Timestamp: 100, Weight: 70})
	assert.Zero(t, monitor.persons[1].BodyMetrics[100].Bmi)

	monitor.updatePerson(model.Person{Valid: true, Person: 1, Size: 175})

	assert.InDelta(t, 22.86, monitor.persons[1].BodyMetrics[100].Bmi, 0.01)
}

type recordingPlugin struct {
	mu     sync.Mutex
	people []*model.PersonMetrics
}

func (p *recordingPlugin) Name() string {
	return "RECORDING"
}

func (p *recordingPlugin) ParseData(person *model.PersonMetrics) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.people = append(p.people, person)

	return nil
}

func (p *recordingPlugin) InitializeData(_ *model.PersonMetrics) error {
	return nil
}

func (p *recordingPlugin) received() []*model.PersonMetrics {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]*model.PersonMetrics(nil), p.people...)
}

func TestDebounceSendsSnapshots(t *testing.T) {
	plugin := &recordingPlugin{}
	monitor := newTestMonitor(t, "recording", func(config.Config) plugins.Plugin { return plugin })

	monitor.persons[1] = &model.PersonMetrics{
		Person:      1,
		Name:        "Jo",
		Updated:     true,
		BodyMetrics: map[int]model.BodyMetric{100: {Timestamp: 100, Weight: 80}},
	}

	monitor.debounce()

	people := plugin.received()
	require.Len(t, people, 1)

	assert.False(t, monitor.persons[1].Updated)
	require.Len(t, people[0].BodyMetrics, 1)

	// A later update must not leak into the snapshot the plugin received.
	monitor.persons[1].BodyMetrics[200] = model.BodyMetric{Timestamp: 200}

	assert.Len(t, people[0].BodyMetrics, 1)
}

type blockingPlugin struct {
	mu        sync.Mutex
	active    int
	maxActive int
}

func (p *blockingPlugin) Name() string {
	return "BLOCKING"
}

func (p *blockingPlugin) ParseData(_ *model.PersonMetrics) error {
	p.mu.Lock()

	p.active++

	if p.active > p.maxActive {
		p.maxActive = p.active
	}

	p.mu.Unlock()

	time.Sleep(10 * time.Millisecond)

	p.mu.Lock()

	p.active--

	p.mu.Unlock()

	return nil
}

func (p *blockingPlugin) InitializeData(_ *model.PersonMetrics) error {
	return nil
}

func (p *blockingPlugin) maxConcurrent() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.maxActive
}

func TestDebounceIsSerialized(t *testing.T) {
	plugin := &blockingPlugin{}
	monitor := newTestMonitor(t, "blocking", func(config.Config) plugins.Plugin { return plugin })

	for id := range 4 {
		monitor.persons[id] = &model.PersonMetrics{
			Person:      id,
			Updated:     true,
			BodyMetrics: map[int]model.BodyMetric{},
		}
	}

	var wg sync.WaitGroup

	for range 4 {
		wg.Go(func() {
			monitor.debounce()
		})
	}

	wg.Wait()

	assert.Equal(t, 1, plugin.maxConcurrent())
}

func TestApplyMergesMeasurements(t *testing.T) {
	monitor := newTestMonitor(t, "", nil)
	monitor.persons[1] = &model.PersonMetrics{Person: 1, BodyMetrics: map[int]model.BodyMetric{}}

	monitor.apply(&model.PartialMetric{
		Person: model.Person{Valid: true, Person: 1, Size: 180, Gender: "male"},
		Weight: model.Weight{Valid: true, Person: 1, Timestamp: 100, Weight: 80},
		Body:   model.Body{Valid: true, Person: 1, Timestamp: 100, Kcal: 1800, Fat: 20},
	})

	person := monitor.persons[1]

	assert.Equal(t, "male", person.Gender)
	assert.True(t, person.Updated)

	metric := person.BodyMetrics[100]
	assert.InDelta(t, 80, metric.Weight, 0.001)
	assert.Equal(t, 1800, metric.Kcal)
	assert.InDelta(t, 24.69, metric.Bmi, 0.01)
}
