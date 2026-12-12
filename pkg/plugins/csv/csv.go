// Package csv writes the measurements of every person to a CSV file.
package csv

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gocarina/gocsv"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
	"github.com/jovandeginste/medisana-bs/pkg/plugins"
)

//nolint:gochecknoinits // plugins register themselves with the registry.
func init() {
	plugins.Register("csv", New)
}

// CSV contains configuration for the CSV plugin.
type CSV struct {
	dir string
	log *slog.Logger
}

// New creates a CSV plugin from the application configuration.
func New(cfg config.Config) plugins.Plugin {
	return &CSV{
		dir: cfg.Plugins["csv"].Dir,
		log: slog.With("plugin", "CSV"),
	}
}

// Name returns the name of the plugin.
func (p *CSV) Name() string {
	return "CSV"
}

// ParseData writes all metrics of a person to its CSV file.
func (p *CSV) ParseData(person *model.PersonMetrics) error {
	p.log.Info("Parsing new data", "person_id", person.Person, "name", person.Name)

	metrics := person.SortedMetrics()
	csvFile := filepath.Join(p.dir, strconv.Itoa(person.Person)+".csv")

	if err := os.MkdirAll(filepath.Dir(csvFile), 0o700); err != nil {
		return fmt.Errorf("create CSV dir: %w", err)
	}

	f, err := os.Create(csvFile)
	if err != nil {
		return fmt.Errorf("create CSV file %s: %w", csvFile, err)
	}
	defer f.Close()

	if err := gocsv.MarshalWithoutHeaders(&metrics, f); err != nil {
		return fmt.Errorf("write CSV file %s: %w", csvFile, err)
	}

	return nil
}

// InitializeData does nothing for the CSV plugin.
func (p *CSV) InitializeData(_ *model.PersonMetrics) error {
	return nil
}
