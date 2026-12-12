package model

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gocarina/gocsv"
)

// ImportCSV loads the CSV file for a person from dir.
// A missing file is not an error; it simply means the person has no history yet.
func ImportCSV(dir string, person int) (BodyMetrics, error) {
	csvFile := filepath.Join(dir, strconv.Itoa(person)+".csv")

	f, err := os.Open(csvFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("open %s: %w", csvFile, err)
	}

	defer f.Close()

	var metrics BodyMetrics

	if err := gocsv.UnmarshalWithoutHeaders(f, &metrics); err != nil {
		return nil, fmt.Errorf("parse %s: %w", csvFile, err)
	}

	return metrics, nil
}
