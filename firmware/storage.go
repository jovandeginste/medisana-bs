//go:build tinygo

package main

import (
	"errors"
	"machine"
)

// storage keeps the configuration in two alternating raw flash sectors.
// This avoids C malloc (which on classic ESP32 is redirected to espradio's
// arena until the radio is initialised) and the LittleFS dependency.
type storage struct {
	slot      int // active record slot, -1 when no valid record exists
	seq       uint32
	hasRecord bool
	atEnd     bool
	force     bool
	cfg       Config
}

func openStorage() (*storage, error) {
	if machine.Flash.Size() < int64(recordSectorSize)*recordNumSlots {
		return nil, errors.New("flash data area too small")
	}

	return &storage{slot: -1}, nil
}

func recordStorageBase() int64 {
	// Keep the records at the top of the flash data area so they survive
	// reflashing a differently sized firmware image.
	return machine.Flash.Size() - int64(recordSectorSize)*recordNumSlots
}

func (s *storage) loadConfig() (Config, bool, error) {
	bestSlot := -1
	bestAtEnd := false
	var bestSeq uint32
	var bestForce bool
	var bestPayload []byte

	buf := make([]byte, recordSectorSize)

	scan := func(base int64, atEnd bool) error {
		for slot := 0; slot < recordNumSlots; slot++ {
			if _, err := machine.Flash.ReadAt(buf, base+int64(slot*recordSectorSize)); err != nil {
				return err
			}

			seq, force, payload, ok := decodeRecord(buf)
			if !ok {
				continue
			}

			if bestSlot < 0 || seq > bestSeq {
				bestSlot = slot
				bestAtEnd = atEnd
				bestSeq = seq
				bestForce = force
				bestPayload = append(bestPayload[:0], payload...)
			}
		}

		return nil
	}

	if err := scan(recordStorageBase(), true); err != nil {
		return Config{}, false, err
	}

	if bestSlot < 0 {
		// One-time migration from the old layout at the start of the data area.
		if err := scan(0, false); err != nil {
			return Config{}, false, err
		}
	}

	if bestSlot < 0 {
		s.slot = -1
		s.seq = 0
		s.hasRecord = false
		s.atEnd = false
		s.force = false
		s.cfg = DefaultConfig()

		return s.cfg, false, nil
	}

	s.slot = bestSlot
	s.seq = bestSeq
	s.hasRecord = true
	s.atEnd = bestAtEnd
	s.force = bestForce

	cfg, err := ParseConfig(bestPayload)
	if err != nil {
		s.cfg = DefaultConfig()

		return s.cfg, true, err
	}

	s.cfg = cfg

	if !s.atEnd {
		// Move a record from the old start-of-data-area layout to the fixed
		// end-of-flash layout so later reflashes cannot move it.
		_ = s.writeRecord(cfg, bestForce)
	}

	return cfg, true, nil
}

func (s *storage) writeRecord(cfg Config, force bool) error {
	payload := FormatConfig(cfg)

	nextSeq := s.seq + 1
	if !s.hasRecord {
		nextSeq = 1
	}

	nextSlot := 0
	if s.hasRecord && s.atEnd {
		nextSlot = 1 - s.slot
	}

	record, err := encodeRecord(nextSeq, force, payload)
	if err != nil {
		return err
	}

	if err := machine.Flash.EraseBlocks(recordStorageBase()/recordSectorSize+int64(nextSlot), 1); err != nil {
		return err
	}

	if _, err := machine.Flash.WriteAt(record, recordStorageBase()+int64(nextSlot*recordSectorSize)); err != nil {
		return err
	}

	s.slot = nextSlot
	s.seq = nextSeq
	s.hasRecord = true
	s.atEnd = true
	s.force = force
	s.cfg = cfg

	return nil
}

func (s *storage) saveConfig(cfg Config) error {
	return s.writeRecord(cfg, false)
}

func (s *storage) forceAP() bool {
	return s.force
}

func (s *storage) setForceAP(enabled bool) error {
	if s.force == enabled {
		return nil
	}

	if !s.hasRecord {
		return errors.New("no configuration stored")
	}

	return s.writeRecord(s.cfg, enabled)
}
