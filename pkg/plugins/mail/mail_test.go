package mail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/config"
	"github.com/jovandeginste/medisana-bs/pkg/model"
)

func testPerson() *model.PersonMetrics {
	person := &model.PersonMetrics{
		Person:      2,
		Name:        "Jo",
		BodyMetrics: map[int]model.BodyMetric{},
	}

	for i, weight := range []float32{81, 80.5, 80, 79.5} {
		timestamp := 100 * (i + 1)
		person.BodyMetrics[timestamp] = model.BodyMetric{
			Timestamp: timestamp,
			Weight:    weight,
			Fat:       20 + float32(i),
		}
	}

	return person
}

func TestLatestMetrics(t *testing.T) {
	plugin := &Mail{metrics: 2}

	metrics := plugin.latestMetrics(testPerson())

	require.Len(t, metrics, 2)
	assert.Equal(t, 300, metrics[0].Body.Timestamp)
	assert.Equal(t, 400, metrics[1].Body.Timestamp)

	// Deltas are calculated against the metric before the window.
	assert.InDelta(t, 0.5, -metrics[0].Annotations.DeltaWeight, 0.001)
	assert.InDelta(t, 1, metrics[0].Annotations.DeltaFat, 0.001)
}

func TestLatestMetricsNegativeWindow(t *testing.T) {
	plugin := &Mail{metrics: -1}

	// A negative window must not panic; it simply shows nothing.
	assert.Empty(t, plugin.latestMetrics(testPerson()))
}

func TestLatestMetricsEmpty(t *testing.T) {
	plugin := &Mail{metrics: 5}

	assert.Empty(t, plugin.latestMetrics(&model.PersonMetrics{BodyMetrics: map[int]model.BodyMetric{}}))
}

func TestRenderDefault(t *testing.T) {
	plugin := &Mail{metrics: 2}

	body, err := plugin.render(testPerson())
	require.NoError(t, err)

	assert.Contains(t, body, "Jo")
	assert.Contains(t, body, "79.5")
	assert.Contains(t, body, "https://scale.dwarfy.be/?p=2")
}

func TestSendMailWithoutRecipients(t *testing.T) {
	plugin := New(config.Config{})

	err := plugin.ParseData(testPerson())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no recipients configured")
}
