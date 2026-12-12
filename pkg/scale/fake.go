package scale

import (
	"bufio"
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

	f, err := os.Open(fakeDataFile)
	if err != nil {
		return fmt.Errorf("open fake data: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)

	if !sleep(ctx, 5*time.Second) {
		return nil
	}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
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

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read fake data: %w", err)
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
