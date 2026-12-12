package model_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/model"
)

func newPerson() *model.PersonMetrics {
	return &model.PersonMetrics{
		Name:        "Jo",
		Person:      2,
		BodyMetrics: map[int]model.BodyMetric{},
	}
}

func TestImportBodyMetrics(t *testing.T) {
	person := newPerson()

	person.ImportBodyMetrics(model.BodyMetrics{
		{Timestamp: 100, Weight: 81.5, Kcal: 1817},
		{Timestamp: 200, Weight: 81.0, Kcal: 1800},
	})

	require.Len(t, person.BodyMetrics, 2)

	first := person.BodyMetrics[100]
	assert.Equal(t, "Jo", first.Name)
	assert.InDelta(t, 81.5, first.Weight, 0.001)
	assert.Equal(t, time.Unix(100, 0).Format(time.RFC3339), first.TimestampString)

	// Importing the same timestamp again updates the existing metric instead of duplicating it.
	person.ImportBodyMetrics(model.BodyMetrics{{Timestamp: 100, Weight: 82}})

	require.Len(t, person.BodyMetrics, 2)
	assert.InDelta(t, 82, person.BodyMetrics[100].Weight, 0.001)
}

func TestSortedMetrics(t *testing.T) {
	person := newPerson()
	person.BodyMetrics = map[int]model.BodyMetric{
		300: {Timestamp: 300},
		100: {Timestamp: 100},
		200: {Timestamp: 200},
	}

	metrics := person.SortedMetrics()

	require.Len(t, metrics, 3)
	assert.Equal(t, 100, metrics[0].Timestamp)
	assert.Equal(t, 200, metrics[1].Timestamp)
	assert.Equal(t, 300, metrics[2].Timestamp)
}

func TestLastMetric(t *testing.T) {
	person := newPerson()

	assert.Nil(t, person.LastMetric())

	person.BodyMetrics = map[int]model.BodyMetric{
		100: {Timestamp: 100, Weight: 81},
		300: {Timestamp: 300, Weight: 79},
		200: {Timestamp: 200, Weight: 80},
	}

	last := person.LastMetric()
	require.NotNil(t, last)
	assert.Equal(t, 300, last.Timestamp)
	assert.InDelta(t, 79, last.Weight, 0.001)
}

func TestImportCSV(t *testing.T) {
	dir := t.TempDir()

	content := "1499553536,Jo,2017-07-09T00:38:56+02:00,81.5,19.8,44.7,4.9,59.3,1817,0\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2.csv"), []byte(content), 0o600))

	metrics, err := model.ImportCSV(dir, 2)
	require.NoError(t, err)
	require.Len(t, metrics, 1)

	metric := metrics[0]
	assert.Equal(t, 1499553536, metric.Timestamp)
	assert.Equal(t, "Jo", metric.Name)
	assert.Equal(t, "2017-07-09T00:38:56+02:00", metric.TimestampString)
	assert.InDelta(t, 81.5, metric.Weight, 0.001)
	assert.InDelta(t, 19.8, metric.Fat, 0.001)
	assert.InDelta(t, 44.7, metric.Muscle, 0.001)
	assert.InDelta(t, 4.9, metric.Bone, 0.001)
	assert.InDelta(t, 59.3, metric.Tbw, 0.001)
	assert.Equal(t, 1817, metric.Kcal)
}

func TestImportCSVMissingFile(t *testing.T) {
	metrics, err := model.ImportCSV(t.TempDir(), 99)
	require.NoError(t, err)
	assert.Nil(t, metrics)
}

func TestWeightTimes(t *testing.T) {
	weight := model.Weight{Timestamp: 100}

	assert.Equal(t, time.Unix(100, 0), weight.ToTime())
	assert.Equal(t, time.Unix(100, 0).Format(time.RFC3339), weight.ToRFC3339())
}

func TestBodyTimes(t *testing.T) {
	body := model.Body{Timestamp: 100}

	assert.Equal(t, time.Unix(100, 0), body.ToTime())
	assert.Equal(t, time.Unix(100, 0).Format(time.RFC3339), body.ToRFC3339())
}

func TestImportCSVUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "2.csv")
	require.NoError(t, os.WriteFile(path, []byte("1,2,3,4,5,6,7,8,9,10\n"), 0o600))
	require.NoError(t, os.Chmod(path, 0o000))

	_, err := model.ImportCSV(dir, 2)
	require.Error(t, err)
}

func TestImportCSVMalformed(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2.csv"), []byte("not-a-timestamp,Jo,2017-07-09T00:38:56+02:00,81.5,19.8,44.7,4.9,59.3,1817,0\n"), 0o600))

	_, err := model.ImportCSV(dir, 2)
	require.Error(t, err)
}
