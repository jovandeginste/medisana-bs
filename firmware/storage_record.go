package main

import (
	"encoding/binary"
	"errors"
)

// Configuration is stored in one of two raw flash sectors so a power loss
// while saving cannot leave the device without a valid configuration.
//
// Record layout (little endian):
//
//	0..3   magic "MBS1"
//	4..7   sequence number
//	8      flags (bit 0: force setup AP)
//	9..10  payload length
//	11..   payload (config.txt contents)
//	last 4 checksum (FNV-1a) of everything before it
const (
	recordMagic0      = 'M'
	recordMagic1      = 'B'
	recordMagic2      = 'S'
	recordMagic3      = '1'
	recordHeaderSize  = 11
	recordFooterSize  = 4
	recordMaxPayload  = maxConfigBytes
	recordMaxSize     = recordHeaderSize + recordMaxPayload + recordFooterSize
	recordSectorSize  = 4096
	recordNumSlots    = 2
	recordFlagForceAP = 1
)

func encodeRecord(seq uint32, forceAP bool, payload []byte) ([]byte, error) {
	if len(payload) > recordMaxPayload {
		return nil, errors.New("config payload too large")
	}

	buf := make([]byte, recordHeaderSize+len(payload)+recordFooterSize)
	buf[0] = recordMagic0
	buf[1] = recordMagic1
	buf[2] = recordMagic2
	buf[3] = recordMagic3
	binary.LittleEndian.PutUint32(buf[4:8], seq)

	if forceAP {
		buf[8] = recordFlagForceAP
	}

	binary.LittleEndian.PutUint16(buf[9:11], uint16(len(payload)))
	copy(buf[recordHeaderSize:], payload)

	checksumOffset := recordHeaderSize + len(payload)
	binary.LittleEndian.PutUint32(buf[checksumOffset:], recordChecksum(buf[:checksumOffset]))

	return buf, nil
}

func decodeRecord(buf []byte) (seq uint32, forceAP bool, payload []byte, ok bool) {
	if len(buf) < recordHeaderSize+recordFooterSize {
		return 0, false, nil, false
	}

	if buf[0] != recordMagic0 || buf[1] != recordMagic1 || buf[2] != recordMagic2 || buf[3] != recordMagic3 {
		return 0, false, nil, false
	}

	seq = binary.LittleEndian.Uint32(buf[4:8])
	forceAP = buf[8]&recordFlagForceAP != 0
	payloadLen := int(binary.LittleEndian.Uint16(buf[9:11]))

	if payloadLen > recordMaxPayload {
		return 0, false, nil, false
	}

	total := recordHeaderSize + payloadLen + recordFooterSize
	if len(buf) < total {
		return 0, false, nil, false
	}

	checksumOffset := recordHeaderSize + payloadLen
	want := binary.LittleEndian.Uint32(buf[checksumOffset:total])
	if want != recordChecksum(buf[:checksumOffset]) {
		return 0, false, nil, false
	}

	return seq, forceAP, buf[recordHeaderSize:checksumOffset], true
}

func recordChecksum(data []byte) uint32 {
	// FNV-1a
	hash := uint32(2166136261)

	for i := range data {
		hash ^= uint32(data[i])
		hash *= 16777619
	}

	return hash
}
