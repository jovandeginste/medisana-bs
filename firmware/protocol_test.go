package main

import (
	"encoding/hex"
	"math"
	"testing"
	"time"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()

	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}

	return b
}

func TestDecodeWeight(t *testing.T) {
	payload := mustHex(t, "1dd61f00fe5427240e00000000020900000000")

	metric, err := Decode(payload, 0)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if !metric.Weight.Valid || metric.Weight.Weight != 81.5 || metric.Weight.Timestamp != 237250388 || metric.Weight.Person != 2 {
		t.Fatalf("unexpected weight: %+v", metric.Weight)
	}

	if metric.Body.Valid || metric.Person.Valid {
		t.Fatal("unexpected body or person data")
	}
}

func TestDecodeWeightWithTimeOffset(t *testing.T) {
	metric, err := Decode(mustHex(t, "1dd61f00fe5427240e00000000020900000000"), 1262304000)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if want := int64(237250388 + 1262304000); metric.Weight.Timestamp != want {
		t.Fatalf("timestamp = %d, want %d", metric.Weight.Timestamp, want)
	}
}

func TestDecodeBody(t *testing.T) {
	metric, err := Decode(mustHex(t, "6f5427240e021907caf04ef2bdf131f0000000"), 0)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	body := metric.Body
	if !body.Valid || body.Timestamp != 237250388 || body.Person != 2 || body.Kcal != 1817 {
		t.Fatalf("unexpected body header: %+v", body)
	}

	for _, check := range []struct {
		name string
		got  float32
		want float32
	}{
		{"fat", body.Fat, 20.2},
		{"tbw", body.Tbw, 59.0},
		{"muscle", body.Muscle, 44.5},
		{"bone", body.Bone, 4.9},
	} {
		if check.got < check.want-0.001 || check.got > check.want+0.001 {
			t.Errorf("%s = %v, want %v", check.name, check.got, check.want)
		}
	}
}

func TestDecodePerson(t *testing.T) {
	metric, err := Decode(mustHex(t, "8400020001286e0003"), 0)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	person := metric.Person
	if !person.Valid || person.Person != 2 || person.Gender != "male" || person.Age != 40 || person.Size != 110 || person.Activity != "high" {
		t.Fatalf("unexpected person: %+v", person)
	}
}

func TestDecodeIntoClearsPreviousResult(t *testing.T) {
	var metric PartialMetric

	if err := decodeInto(mustHex(t, "1dd61f00fe5427240e00000000020900000000"), 0, &metric); err != nil {
		t.Fatalf("decodeInto weight: %v", err)
	}

	if !metric.Weight.Valid {
		t.Fatal("weight not decoded")
	}

	if err := decodeInto(mustHex(t, "6f5427240e021907caf04ef2bdf131f0000000"), 0, &metric); err != nil {
		t.Fatalf("decodeInto body: %v", err)
	}

	if metric.Weight.Valid || !metric.Body.Valid {
		t.Fatalf("stale fields after reuse: %+v", metric)
	}
}

func TestDecodeInvalid(t *testing.T) {
	for _, payload := range [][]byte{
		nil,
		{0xFF},
		mustHex(t, "6f0123"),
		mustHex(t, "1d01"),
		mustHex(t, "8400"),
	} {
		if _, err := Decode(payload, 0); err == nil {
			t.Errorf("Decode(%x) succeeded, want error", payload)
		}
	}
}

func TestSanitizeTimestamp(t *testing.T) {
	if got := sanitizeTimestamp(math.MaxInt32, 0); got != 0 {
		t.Errorf("max int32 = %d, want 0", got)
	}

	if got := sanitizeTimestamp(100, 50); got != 150 {
		t.Errorf("offset = %d, want 150", got)
	}

	if got := sanitizeTimestamp(math.MaxInt32-10, 100); got != math.MaxInt32-10 {
		t.Errorf("overflow guard = %d, want %d", got, math.MaxInt32-10)
	}
}

func TestGenerateTime(t *testing.T) {
	payload := generateTime()
	if len(payload) != 5 || payload[0] != 2 {
		t.Fatalf("unexpected payload %x", payload)
	}

	got := int64(uint32(payload[1]) | uint32(payload[2])<<8 | uint32(payload[3])<<16 | uint32(payload[4])<<24)
	want := time.Now().Unix() - 1262304000

	if got < want-2 || got > want+2 {
		t.Fatalf("time = %d, want ~%d", got, want)
	}
}
