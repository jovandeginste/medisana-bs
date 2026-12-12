// Package model contains the domain types shared by the scale monitor and its plugins.
package model

import (
	"time"
)

// PersonMetrics has all data about a single person, including a list of measurements (body metrics).
type PersonMetrics struct {
	Name        string
	Person      int
	Gender      string
	Age         int
	Size        int
	Activity    string
	Updated     bool
	BodyMetrics map[int]BodyMetric
}

// BodyMetrics is shorthand for a list of BodyMetrics.
type BodyMetrics []BodyMetric

// BodyMetric is a single tuple of measurements for a given person.
type BodyMetric struct {
	Timestamp       int     `json:"-"`
	Name            string  `json:"name"`
	TimestampString string  `json:"timestamp"`
	Weight          float32 `json:"weight"`
	Fat             float32 `json:"fat"`
	Muscle          float32 `json:"muscle"`
	Bone            float32 `json:"bone"`
	Tbw             float32 `json:"tbw"`
	Kcal            int     `json:"kcal"`
	Bmi             float32 `json:"bmi"`
}

// ToTime converts the timestamp to a time.Time.
func (b *BodyMetric) ToTime() time.Time {
	return time.Unix(int64(b.Timestamp), 0)
}

// ToRFC3339 formats the timestamp as an RFC3339 string.
func (b *BodyMetric) ToRFC3339() string {
	return b.ToTime().Format(time.RFC3339)
}

// AnnotatedBodyMetric contains the values of BodyMetric plus some custom annotations plugins to show.
type AnnotatedBodyMetric struct {
	BodyMetric  BodyMetric
	Annotations BodyMetricAnnotations
}

// BodyMetricAnnotations contains annotations to a given BodyMetric.
type BodyMetricAnnotations struct {
	Time        time.Time
	DeltaWeight float32
	DeltaFat    float32
	DeltaMuscle float32
	DeltaBone   float32
	DeltaTbw    float32
	DeltaKcal   int
	DeltaBmi    float32
}

// Person contains some fairly static data about a person.
type Person struct {
	Valid    bool   `json:"valid"`
	Person   int    `json:"person"`
	Gender   string `json:"gender"`
	Age      int    `json:"age"`
	Size     int    `json:"size"`
	Activity string `json:"activity"`
}

// Weight contains a single weight measurement for a person.
type Weight struct {
	Valid     bool    `json:"valid"`
	Weight    float32 `json:"weight"`
	Timestamp int     `json:"timestamp"`
	Person    int     `json:"person"`
}

// ToTime converts the timestamp to a time.Time.
func (w *Weight) ToTime() time.Time {
	return time.Unix(int64(w.Timestamp), 0)
}

// ToRFC3339 formats the timestamp as an RFC3339 string.
func (w *Weight) ToRFC3339() string {
	return w.ToTime().Format(time.RFC3339)
}

// Body contains secondary measurements for a person.
type Body struct {
	Valid     bool    `json:"valid"`
	Timestamp int     `json:"timestamp"`
	Person    int     `json:"person"`
	Kcal      int     `json:"kcal"`
	Fat       float32 `json:"fat"`
	Tbw       float32 `json:"tbw"`
	Muscle    float32 `json:"muscle"`
	Bone      float32 `json:"bone"`
}

// ToTime converts the timestamp to a time.Time.
func (b *Body) ToTime() time.Time {
	return time.Unix(int64(b.Timestamp), 0)
}

// ToRFC3339 formats the timestamp as an RFC3339 string.
func (b *Body) ToRFC3339() string {
	return b.ToTime().Format(time.RFC3339)
}

// PartialMetric contains either type of measurement sent by the scale.
type PartialMetric struct {
	Person Person
	Weight Weight
	Body   Body
}
