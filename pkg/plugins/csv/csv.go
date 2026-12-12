// Package csv writes the measurements of every person to a CSV file.
package csv

import (
	"errors"
	"fmt"
	"io/fs"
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

	tmp, err := os.CreateTemp(filepath.Dir(csvFile), "."+filepath.Base(csvFile)+".*")
	if err != nil {
		return fmt.Errorf("create temporary CSV file: %w", err)
	}

	tmpName := tmp.Name()
	closed := false

	defer func() {
		if !closed {
			if err := tmp.Close(); err != nil {
				p.log.Warn("Could not close temporary CSV file", "err", err)
			}
		}

		if err := os.Remove(tmpName); err != nil && !errors.Is(err, fs.ErrNotExist) {
			p.log.Warn("Could not remove temporary CSV file", "err", err)
		}
	}()

	if err := gocsv.MarshalWithoutHeaders(&metrics, tmp); err != nil {
		return fmt.Errorf("write CSV file %s: %w", csvFile, err)
	}

	if err := tmp.Chmod(0o644); err != nil {
		return fmt.Errorf("chmod temporary CSV file: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary CSV file: %w", err)
	}

	closed = true

	// Replace the old file only after the new one is completely written.
	if err := os.Rename(tmpName, csvFile); err != nil {
		return fmt.Errorf("replace CSV file %s: %w", csvFile, err)
	}

	return nil
}

// InitializeData does nothing for the CSV plugin.
func (p *CSV) InitializeData(_ *model.PersonMetrics) error {
	return nil
}
