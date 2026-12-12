// Package mail contains the HTML views used by the mail plugin.
package mail

import "github.com/jovandeginste/medisana-bs/pkg/model"

// Data is the input of the default mail template.
type Data struct {
	PersonName string
	PersonID   int
	Metrics    []Metric
}

// Metric is a single annotated measurement shown in the mail.
type Metric struct {
	Body        model.BodyMetric
	Annotations model.BodyMetricAnnotations
}

const (
	tableStyle  = "width: 100%; border: 1px solid black;"
	headerStyle = "text-align: center; color: white; background-color: black; " +
		"padding: 5px; border: 1px solid black;"
	cellStyle = "text-align: right; padding: 5px; border: 1px solid black;"
)

// deltaStyle colors a cell green when the change is an improvement, red otherwise.
// A lower value is better unless higherIsBetter is set.
func deltaStyle(delta float64, higherIsBetter bool) string {
	improved := delta <= 0
	if higherIsBetter {
		improved = delta >= 0
	}

	color := "red"
	if improved {
		color = "green"
	}

	return "text-align: right; color: " + color + "; padding: 5px; border: 1px solid black;"
}
