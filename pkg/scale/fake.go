package scale

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"
)

const fakeDataFile = "testdata"

// fakeBluetooth fakes receiving data, triggering the plugins.
//
// It pretends to receive data from a scale, which should trigger all the configured plugins.
// This can be used to test configurations and/or new plugins.
func (m *Monitor) fakeBluetooth(ctx context.Context) error {
	m.log.Info("Sending fake data from 'testdata' to the indicator parser... (waiting 5 seconds)", "file", fakeDataFile)

	data, err := os.ReadFile(fakeDataFile)
	if err != nil {
		return fmt.Errorf("read fake data: %w", err)
	}

	if !sleep(ctx, 5*time.Second) {
		return nil
	}

	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		m.log.Info("Sending data", "data", line)

		payload, err := hex.DecodeString(line)
		if err != nil {
			return fmt.Errorf("decode line %q: %w", line, err)
		}

		m.decodeData(payload)

		if !sleep(ctx, 100*time.Millisecond) {
			return nil
		}
	}

	if !sleep(ctx, time.Second) {
		return nil
	}

	m.debounce()

	m.log.Info("Finished sending fake data, waiting for the context to be cancelled")

	<-ctx.Done()

	return nil
}

// sleep waits for the given duration and reports whether the context is still alive.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
