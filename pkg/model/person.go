package model

import (
	"cmp"
	"slices"
)

// SortedMetrics returns the person's metrics sorted by timestamp.
func (person *PersonMetrics) SortedMetrics() BodyMetrics {
	metrics := make(BodyMetrics, 0, len(person.BodyMetrics))

	for _, metric := range person.BodyMetrics {
		metrics = append(metrics, metric)
	}

	slices.SortFunc(metrics, func(a, b BodyMetric) int {
		return cmp.Compare(a.Timestamp, b.Timestamp)
	})

	return metrics
}

// ImportBodyMetrics will import extra metrics to a person.
func (person *PersonMetrics) ImportBodyMetrics(metrics BodyMetrics) {
	for _, update := range metrics {
		bodyMetric, ok := person.BodyMetrics[update.Timestamp]
		if !ok {
			bodyMetric = BodyMetric{}
		}

		bodyMetric.Weight = update.Weight
		bodyMetric.Timestamp = update.Timestamp
		bodyMetric.Kcal = update.Kcal
		bodyMetric.Fat = update.Fat
		bodyMetric.Tbw = update.Tbw
		bodyMetric.Muscle = update.Muscle
		bodyMetric.Bone = update.Bone
		bodyMetric.Bmi = update.Bmi
		bodyMetric.TimestampString = update.ToRFC3339()
		bodyMetric.Name = person.Name

		person.BodyMetrics[update.Timestamp] = bodyMetric
	}
}

// LastMetric returns the most recent metric, or nil if the person has no metrics.
func (person *PersonMetrics) LastMetric() *BodyMetric {
	metrics := person.SortedMetrics()
	if len(metrics) == 0 {
		return nil
	}

	return &metrics[len(metrics)-1]
}
