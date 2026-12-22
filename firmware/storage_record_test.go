package main

import (
	"bytes"
	"testing"
)

func TestRecordRoundTrip(t *testing.T) {
	payload := []byte("wifiSSID = TestNet\ndeviceID = AA:BB:CC:DD:EE:FF\n")

	record, err := encodeRecord(42, true, payload)
	if err != nil {
		t.Fatalf("encodeRecord: %v", err)
	}

	seq, force, got, ok := decodeRecord(record)
	if !ok {
		t.Fatal("decodeRecord rejected valid record")
	}

	if seq != 42 || !force || !bytes.Equal(got, payload) {
		t.Fatalf("decoded seq=%d force=%v payload=%q", seq, force, got)
	}
}

func TestRecordSupportsTrailingFlashBytes(t *testing.T) {
	record, err := encodeRecord(7, false, []byte("x"))
	if err != nil {
		t.Fatalf("encodeRecord: %v", err)
	}

	sector := make([]byte, recordSectorSize)
	copy(sector, record)
	for i := len(record); i < len(sector); i++ {
		sector[i] = 0xff
	}

	seq, force, payload, ok := decodeRecord(sector)
	if !ok || seq != 7 || force || string(payload) != "x" {
		t.Fatalf("decodeRecord sector failed: ok=%v seq=%d force=%v payload=%q", ok, seq, force, payload)
	}
}

func TestRecordRejectsCorruption(t *testing.T) {
	record, err := encodeRecord(1, false, []byte("hello"))
	if err != nil {
		t.Fatalf("encodeRecord: %v", err)
	}

	corrupt := append([]byte(nil), record...)
	corrupt[len(corrupt)-1] ^= 0xff

	if _, _, _, ok := decodeRecord(corrupt); ok {
		t.Fatal("decodeRecord accepted bad checksum")
	}

	badMagic := append([]byte(nil), record...)
	badMagic[0] = 'X'

	if _, _, _, ok := decodeRecord(badMagic); ok {
		t.Fatal("decodeRecord accepted bad magic")
	}

	if _, _, _, ok := decodeRecord(record[:recordHeaderSize]); ok {
		t.Fatal("decodeRecord accepted truncated record")
	}

	if _, _, _, ok := decodeRecord(nil); ok {
		t.Fatal("decodeRecord accepted empty buffer")
	}
}

func TestRecordPayloadLimit(t *testing.T) {
	if _, err := encodeRecord(1, false, make([]byte, recordMaxPayload+1)); err == nil {
		t.Fatal("encodeRecord accepted oversized payload")
	}

	record, err := encodeRecord(1, false, make([]byte, recordMaxPayload))
	if err != nil {
		t.Fatalf("encodeRecord max payload: %v", err)
	}

	if _, _, _, ok := decodeRecord(record); !ok {
		t.Fatal("decodeRecord rejected max payload")
	}
}
