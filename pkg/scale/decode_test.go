package scale

import (
	"encoding/hex"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustDecodeHex(t *testing.T, value string) []byte {
	t.Helper()

	data, err := hex.DecodeString(value)
	require.NoError(t, err)

	return data
}

func TestDecodeWeight(t *testing.T) {
	payload := mustDecodeHex(t, "1dd61f00fe5427240e00000000020900000000")

	metric, err := Decode(payload, 0)
	require.NoError(t, err)

	assert.True(t, metric.Weight.Valid)
	assert.InDelta(t, 81.5, metric.Weight.Weight, 0.001)
	assert.Equal(t, 237250388, metric.Weight.Timestamp)
	assert.Equal(t, 2, metric.Weight.Person)

	assert.False(t, metric.Body.Valid)
	assert.False(t, metric.Person.Valid)
}

func TestDecodeWeightWithTimeOffset(t *testing.T) {
	payload := mustDecodeHex(t, "1dd61f00fe5427240e00000000020900000000")

	metric, err := Decode(payload, 1262304000)
	require.NoError(t, err)

	assert.Equal(t, 237250388+1262304000, metric.Weight.Timestamp)
}

func TestDecodeBody(t *testing.T) {
	payload := mustDecodeHex(t, "6f5427240e021907caf04ef2bdf131f0000000")

	metric, err := Decode(payload, 0)
	require.NoError(t, err)

	body := metric.Body

	assert.True(t, body.Valid)
	assert.Equal(t, 237250388, body.Timestamp)
	assert.Equal(t, 2, body.Person)
	assert.Equal(t, 1817, body.Kcal)
	assert.InDelta(t, 20.2, body.Fat, 0.001)
	assert.InDelta(t, 59.0, body.Tbw, 0.001)
	assert.InDelta(t, 44.5, body.Muscle, 0.001)
	assert.InDelta(t, 4.9, body.Bone, 0.001)
}

func TestDecodePerson(t *testing.T) {
	// 0x84 | 0x00 0x02 | 0x00 0x01 | 40 | 110 | 0x00 | 3
	payload := mustDecodeHex(t, "8400020001286e0003")

	metric, err := Decode(payload, 0)
	require.NoError(t, err)

	person := metric.Person

	assert.True(t, person.Valid)
	assert.Equal(t, 2, person.Person)
	assert.Equal(t, "male", person.Gender)
	assert.Equal(t, 40, person.Age)
	assert.Equal(t, 110, person.Size)
	assert.Equal(t, "high", person.Activity)
}

func TestDecodeInvalid(t *testing.T) {
	_, err := Decode(nil, 0)
	require.Error(t, err)

	_, err = Decode([]byte{0xFF}, 0)
	require.Error(t, err)

	_, err = Decode(mustDecodeHex(t, "6f0123"), 0)
	require.Error(t, err)
}

func TestSanitizeTimestamp(t *testing.T) {
	assert.Equal(t, 0, sanitizeTimestamp(math.MaxInt32, 0))
	assert.Equal(t, 150, sanitizeTimestamp(100, 50))
	// The offset must not push the timestamp over MaxInt32.
	assert.Equal(t, math.MaxInt32-10, sanitizeTimestamp(math.MaxInt32-10, 100))
}

func TestGenerateTime(t *testing.T) {
	payload := generateTime()

	require.Len(t, payload, 5)
	assert.Equal(t, byte(2), payload[0])

	got := int64(uint32(payload[1]) | uint32(payload[2])<<8 | uint32(payload[3])<<16 | uint32(payload[4])<<24)
	expected := time.Now().Unix() - 1262304000

	assert.InDelta(t, expected, got, 2)
}
