package plugins_test

import (
	"errors"
	"io"
	"log/slog"
	"sync"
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

type fakePlugin struct {
	name string
	err  error

	mu          sync.Mutex
	parsed      []*model.PersonMetrics
	initialized []*model.PersonMetrics
}

func (p *fakePlugin) Name() string {
	return p.name
}

func (p *fakePlugin) ParseData(person *model.PersonMetrics) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.parsed = append(p.parsed, person)

	return p.err
}

func (p *fakePlugin) InitializeData(person *model.PersonMetrics) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.initialized = append(p.initialized, person)

	return p.err
}

func TestRegisterDuplicatePanics(t *testing.T) {
	factory := func(config.Config) plugins.Plugin { return &fakePlugin{name: "DUPLICATE"} }

	plugins.Register("duplicate", factory)

	require.Panics(t, func() {
		plugins.Register("duplicate", factory)
	})
}

func TestManager(t *testing.T) {
	working := &fakePlugin{name: "OK"}
	failing := &fakePlugin{name: "FAILING", err: errors.New("boom")}

	plugins.Register("test-working", func(config.Config) plugins.Plugin { return working })
	plugins.Register("test-failing", func(config.Config) plugins.Plugin { return failing })

	cfg := config.Config{
		Plugins: map[string]config.PluginConfig{
			"test-working": {},
			"test-failing": {},
			"unknown":      {},
		},
	}

	manager := plugins.NewManager(cfg, testLogger())
	require.NotNil(t, manager)

	person := &model.PersonMetrics{Person: 1, BodyMetrics: map[int]model.BodyMetric{}}

	manager.InitializeData(person)
	manager.ParseData(person)

	assert.Len(t, working.parsed, 1)
	assert.Len(t, working.initialized, 1)
	assert.Len(t, failing.parsed, 1)
	assert.Len(t, failing.initialized, 1)
}

func TestManagerWithoutPlugins(t *testing.T) {
	manager := plugins.NewManager(config.Config{}, testLogger())
	require.NotNil(t, manager)

	person := &model.PersonMetrics{Person: 1}

	// Neither call should panic or block when no plugins are configured.
	manager.InitializeData(person)
	manager.ParseData(person)
}
