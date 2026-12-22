package main

// This file contains the pure protocol logic shared with the host version in
// pkg/scale. It is compiled by both TinyGo and the regular Go toolchain (so the
// tests run on a laptop) and therefore must not import any hardware packages.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

// PersonData is the static data of a person as sent by the scale.
type PersonData struct {
	Valid    bool
	Person   int
	Gender   string
	Age      int
	Size     int
	Activity string
}

// WeightData is a weight measurement sent by the scale.
type WeightData struct {
	Valid     bool
	Weight    float32
	Timestamp int64
	Person    int
}

// BodyData contains the secondary measurements sent by the scale.
type BodyData struct {
	Valid     bool
	Timestamp int64
	Person    int
	Kcal      int
	Fat       float32
	Tbw       float32
	Muscle    float32
	Bone      float32
}

// PartialMetric contains whichever part the scale sent in one notification.
type PartialMetric struct {
	Person PersonData
	Weight WeightData
	Body   BodyData
}

func decodeGender(data byte) string {
	if data == 1 {
		return "male"
	}

	return "female"
}

func decodeActivity(data byte) string {
	if data == 3 {
		return "high"
	}

	return "normal"
}

// decodePerson decodes the person data characteristic.
func decodePerson(data []byte) PersonData {
	return PersonData{
		Valid:    data[0] == 0x84,
		Person:   int(data[2]),
		Gender:   decodeGender(data[4]),
		Age:      int(data[5]),
		Size:     int(data[6]),
		Activity: decodeActivity(data[8]),
	}
}

// decodeWeight decodes the weight data characteristic.
func decodeWeight(data []byte, timeOffset int64) WeightData {
	return WeightData{
		Valid:     data[0] == 0x1d,
		Weight:    float32(decode16(data, 1)) / 100.0,
		Timestamp: sanitizeTimestamp(int64(decode32(data, 5)), timeOffset),
		Person:    int(data[13]),
	}
}

// decodeBody decodes the body data characteristic.
func decodeBody(data []byte, timeOffset int64) BodyData {
	return BodyData{
		Valid:     data[0] == 0x6f,
		Timestamp: sanitizeTimestamp(int64(decode32(data, 1)), timeOffset),
		Person:    int(data[5]),
		Kcal:      decode16(data, 6),
		Fat:       smallValue(decode16(data, 8)),
		Tbw:       smallValue(decode16(data, 10)),
		Muscle:    smallValue(decode16(data, 12)),
		Bone:      smallValue(decode16(data, 14)),
	}
}

func smallValue(value int) float32 {
	return float32(0x0fff&value) / 10.0
}

func decode16(data []byte, firstByte int) int {
	return int(binary.LittleEndian.Uint16(data[firstByte : firstByte+2]))
}

func decode32(data []byte, firstByte int) uint32 {
	return binary.LittleEndian.Uint32(data[firstByte : firstByte+4])
}

func sanitizeTimestamp(timestamp, timeOffset int64) int64 {
	if timestamp >= math.MaxInt32 {
		return 0
	}

	if timeOffset <= 0 {
		return timestamp
	}

	if timestamp+timeOffset < math.MaxInt32 {
		return timestamp + timeOffset
	}

	return timestamp
}

// Decode converts a raw scale payload into a partial metric.
func Decode(data []byte, timeOffset int64) (*PartialMetric, error) {
	result := new(PartialMetric)
	if err := decodeInto(data, timeOffset, result); err != nil {
		return nil, err
	}

	return result, nil
}

// decodeInto converts a raw scale payload into an existing partial metric.
func decodeInto(data []byte, timeOffset int64, result *PartialMetric) error {
	if len(data) == 0 {
		return errors.New("empty payload")
	}

	*result = PartialMetric{}

	switch data[0] {
	case 0x84:
		if len(data) < 9 {
			return fmt.Errorf("person payload too short: %d bytes", len(data))
		}

		result.Person = decodePerson(data)
	case 0x1D:
		if len(data) < 14 {
			return fmt.Errorf("weight payload too short: %d bytes", len(data))
		}

		result.Weight = decodeWeight(data, timeOffset)
	case 0x6F:
		if len(data) < 16 {
			return fmt.Errorf("body payload too short: %d bytes", len(data))
		}

		result.Body = decodeBody(data, timeOffset)
	default:
		return fmt.Errorf("unhandled data: [% X]", data)
	}

	return nil
}

// generateTime returns the payload that sets the scale's clock.
// The scale counts seconds since 2010-01-01T00:00:00Z (1262304000).
func generateTime() []byte {
	payload := make([]byte, 5)
	binary.LittleEndian.PutUint32(payload[1:], uint32(time.Now().Unix()-1262304000))
	payload[0] = 2

	return payload
}
