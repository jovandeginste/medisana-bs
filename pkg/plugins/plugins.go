// Package plugins provides the plugin registry and the interface implemented by all plugins.
package plugins

import (
	"fmt"
	"log/slog"
	"sort"
	"sync"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
)

// Plugin is implemented by every way of publishing scale measurements.
type Plugin interface {
	// Name returns the human readable name of the plugin.
	Name() string
	// ParseData publishes new data for a given person.
	ParseData(person *model.PersonMetrics) error
	// InitializeData is called once for every known person after its history was loaded.
	InitializeData(person *model.PersonMetrics) error
}

// Factory creates a plugin from the application configuration.
type Factory func(cfg config.Config) Plugin

var (
	registry   = map[string]Factory{}
	registryMu sync.Mutex
)

// Register makes a plugin available under name. It is intended to be called from init functions.
func Register(name string, factory Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()

	if _, exists := registry[name]; exists {
		panic(fmt.Sprintf("plugin %q registered twice", name))
	}

	registry[name] = factory
}

// Manager owns the configured plugins.
type Manager struct {
	log     *slog.Logger
	plugins []namedPlugin
}

type namedPlugin struct {
	name   string
	plugin Plugin
}

// NewManager initializes every plugin that is both configured and registered.
func NewManager(cfg config.Config, log *slog.Logger) (*Manager, error) {
	registryMu.Lock()
	defer registryMu.Unlock()

	names := make([]string, 0, len(cfg.Plugins))
	for name := range cfg.Plugins {
		names = append(names, name)
	}

	sort.Strings(names)

	m := &Manager{log: log.With("component", "plugins")}

	for _, name := range names {
		factory, known := registry[name]
		if !known {
			m.log.Warn("Unknown plugin", "name", name)

			continue
		}

		plugin := factory(cfg)
		m.plugins = append(m.plugins, namedPlugin{name: name, plugin: plugin})

		m.log.Info("Plugin initialized", "name", plugin.Name())
	}

	return m, nil
}

// ParseData sends new data for a person to every configured plugin concurrently.
func (m *Manager) ParseData(person *model.PersonMetrics) {
	m.forEach("parse", func(p Plugin) error {
		return p.ParseData(person)
	})
}

// InitializeData sends the initial data of a person to every configured plugin concurrently.
func (m *Manager) InitializeData(person *model.PersonMetrics) {
	m.forEach("initialize", func(p Plugin) error {
		return p.InitializeData(person)
	})
}

func (m *Manager) forEach(action string, fn func(Plugin) error) {
	var wg sync.WaitGroup

	for _, entry := range m.plugins {
		wg.Add(1)

		go func(entry namedPlugin) {
			defer wg.Done()

			if err := fn(entry.plugin); err != nil {
				m.log.Error("Plugin failed", "plugin", entry.name, "action", action, "err", err)

				return
			}

			m.log.Debug("Plugin succeeded", "plugin", entry.name, "action", action)
		}(entry)
	}

	wg.Wait()
}
