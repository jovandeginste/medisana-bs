// Package scale monitors a Medisana Bluetooth scale and turns its payloads into measurements.
package scale

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"sync"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

// Monitor owns the people, their measurements and the plugin manager.
type Monitor struct {
	cfg     config.Config
	log     *slog.Logger
	plugins *plugins.Manager

	metrics chan *model.PartialMetric
	persons map[int]*model.PersonMetrics
	mu      sync.Mutex

	debounceMu sync.Mutex

	done <-chan struct{}
}

// New creates a Monitor, but does not start it yet.
func New(cfg config.Config, manager *plugins.Manager, log *slog.Logger) *Monitor {
	return &Monitor{
		cfg:     cfg,
		log:     log.With("component", "scale"),
		plugins: manager,
		metrics: make(chan *model.PartialMetric, 2),
		persons: map[int]*model.PersonMetrics{},
	}
}

// Run initializes the people, starts parsing metrics and monitors the scale until the context is cancelled.
func (m *Monitor) Run(ctx context.Context) error {
	m.done = ctx.Done()

	if err := m.initPersons(); err != nil {
		return err
	}

	go m.parseMetrics(ctx)

	m.log.Info("Starting Bluetooth Scale monitor")

	if m.cfg.FakeIt {
		return m.fakeBluetooth(ctx)
	}

	return m.bluetooth(ctx)
}

// initPersons loads the history of every configured person and notifies the plugins.
func (m *Monitor) initPersons() error {
	for name, c := range m.cfg.People {
		person := &model.PersonMetrics{
			Person:      c.ID,
			Name:        name,
			BodyMetrics: map[int]model.BodyMetric{},
		}

		metrics, err := model.ImportCSV(m.cfg.CSVDir, c.ID)
		if err != nil {
			return fmt.Errorf("import CSV history for %q: %w", name, err)
		}

		person.ImportBodyMetrics(metrics)

		m.log.Debug("Imported person", "person_id", c.ID, "name", name, "metrics", len(person.BodyMetrics))

		m.persons[c.ID] = person

		m.plugins.InitializeData(snapshot(person))
	}

	return nil
}

func (m *Monitor) parseMetrics(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case partialMetric := <-m.metrics:
			m.apply(partialMetric)
		}
	}
}

func (m *Monitor) apply(partialMetric *model.PartialMetric) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.updatePerson(partialMetric.Person)
	m.updateBody(partialMetric.Body)
	m.updateWeight(partialMetric.Weight)
}

func (m *Monitor) getPersonMetrics(personID int) *model.PersonMetrics {
	return m.persons[personID]
}

func (m *Monitor) updatePerson(update model.Person) {
	if !update.Valid {
		return
	}

	m.log.Info("Received person metrics", "person", fmt.Sprintf("%+v", update))

	person := m.getPersonMetrics(update.Person)
	if person == nil {
		m.log.Warn("Received metrics for an unknown person", "person_id", update.Person)

		return
	}

	person.Gender = update.Gender
	person.Age = update.Age
	person.Size = update.Size
	person.Activity = update.Activity

	// Earlier measurements may have been stored before the size was known.
	if update.Size > 0 {
		for timestamp, metric := range person.BodyMetrics {
			if metric.Weight <= 0 {
				continue
			}

			metric.Bmi = bmi(metric.Weight, update.Size)
			person.BodyMetrics[timestamp] = metric
		}
	}
}

func (m *Monitor) updateBody(update model.Body) {
	if !update.Valid {
		return
	}

	m.log.Info("Received body metrics", "body", fmt.Sprintf("%+v", update))

	person := m.getPersonMetrics(update.Person)
	if person == nil {
		m.log.Warn("Received metrics for an unknown person", "person_id", update.Person)

		return
	}

	person.Updated = true

	bodyMetric, ok := person.BodyMetrics[update.Timestamp]
	if !ok {
		m.log.Info("No body metric - creating")
	}

	bodyMetric.Timestamp = update.Timestamp
	bodyMetric.Kcal = update.Kcal
	bodyMetric.Fat = update.Fat
	bodyMetric.Tbw = update.Tbw
	bodyMetric.Muscle = update.Muscle
	bodyMetric.Bone = update.Bone
	bodyMetric.TimestampString = update.ToRFC3339()
	bodyMetric.Name = person.Name

	person.BodyMetrics[update.Timestamp] = bodyMetric
}

func (m *Monitor) updateWeight(update model.Weight) {
	if !update.Valid {
		return
	}

	m.log.Info("Received weight metrics", "weight", fmt.Sprintf("%+v", update))

	person := m.getPersonMetrics(update.Person)
	if person == nil {
		m.log.Warn("Received metrics for an unknown person", "person_id", update.Person)

		return
	}

	person.Updated = true

	bodyMetric, ok := person.BodyMetrics[update.Timestamp]
	if !ok {
		m.log.Info("No body metric - creating")
	}

	bodyMetric.Weight = update.Weight
	bodyMetric.Timestamp = update.Timestamp
	bodyMetric.TimestampString = update.ToRFC3339()
	bodyMetric.Name = person.Name

	if bodyMetric.Weight > 0 && person.Size > 0 {
		bodyMetric.Bmi = bmi(bodyMetric.Weight, person.Size)
	}

	person.BodyMetrics[update.Timestamp] = bodyMetric
}

func bmi(weight float32, size int) float32 {
	return weight / float32(math.Pow(float64(size)/100, 2))
}

// debounce sends all updated people to the plugins.
// Runs are serialized so a slow plugin cannot make two runs write the same files at once.
func (m *Monitor) debounce() {
	m.debounceMu.Lock()
	defer m.debounceMu.Unlock()

	m.mu.Lock()

	updated := make([]*model.PersonMetrics, 0, len(m.persons))

	for _, person := range m.persons {
		if !person.Updated {
			continue
		}

		person.Updated = false

		updated = append(updated, snapshot(person))
	}

	m.mu.Unlock()

	for _, person := range updated {
		m.log.Info("Person updated, calling all plugins", "person_id", person.Person, "name", person.Name)
		m.plugins.ParseData(person)
	}
}

// snapshot returns a copy of the person and its metrics that is safe to use outside the monitor lock.
func snapshot(person *model.PersonMetrics) *model.PersonMetrics {
	clone := *person
	clone.BodyMetrics = maps.Clone(person.BodyMetrics)

	return &clone
}
