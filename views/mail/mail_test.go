package mail

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jovandeginste/medisana-bs/pkg/model"
)

func testData() Data {
	first := time.Unix(1599553536, 0)
	second := first.Add(time.Hour)

	return Data{
		PersonName: "Jo",
		PersonID:   2,
		Metrics: []Metric{
			{
				Body: model.BodyMetric{
					Name: "Jo", Timestamp: 1599553536, Weight: 81.5, Fat: 20.2,
					Muscle: 44.5, Bone: 4.9, Tbw: 59, Kcal: 1817, Bmi: 24.7,
				},
				Annotations: model.BodyMetricAnnotations{
					Time: first, DeltaWeight: -0.5, DeltaFat: -0.2, DeltaMuscle: 0.2,
					DeltaBone: 0.1, DeltaTbw: 0.1, DeltaKcal: -10, DeltaBmi: -0.1,
				},
			},
			{
				Body: model.BodyMetric{
					Name: "Jo", Timestamp: 1599557136, Weight: 81, Fat: 20,
					Muscle: 44.3, Bone: 4.8, Tbw: 58.9, Kcal: 1827, Bmi: 24.6,
				},
				Annotations: model.BodyMetricAnnotations{
					Time: second, DeltaWeight: 0.5, DeltaFat: 0.2, DeltaMuscle: -0.2,
					DeltaBone: -0.1, DeltaTbw: -0.1, DeltaKcal: 10, DeltaBmi: 0.1,
				},
			},
		},
	}
}

func TestDeltaStyle(t *testing.T) {
	assert.Contains(t, deltaStyle(-1, false), "green")
	assert.Contains(t, deltaStyle(1, false), "red")
	assert.Contains(t, deltaStyle(1, true), "green")
	assert.Contains(t, deltaStyle(-1, true), "red")
}

func TestDefault(t *testing.T) {
	var buf bytes.Buffer

	require.NoError(t, Default(testData()).Render(context.Background(), &buf))

	html := buf.String()

	assert.Contains(t, html, "Jo")
	assert.Contains(t, html, "81.5")
	assert.Contains(t, html, "24.7")
	assert.Contains(t, html, "2 metingen")
	assert.Contains(t, html, "https://scale.dwarfy.be/?p=2")
}

func TestDefaultNoMetrics(t *testing.T) {
	var buf bytes.Buffer

	data := Data{PersonName: "Jo", PersonID: 2}

	require.NoError(t, Default(data).Render(context.Background(), &buf))

	assert.Contains(t, buf.String(), "0 metingen")
	assert.NotContains(t, buf.String(), "<td")
}
