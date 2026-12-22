package main

import "testing"

func TestScaleStateMerge(t *testing.T) {
	cfg := validTestConfig()
	cfg.People[1] = "Jo"

	var state scaleState
	ts := int64(237250388 + 1262304000)

	state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 81.5, Timestamp: ts, Person: 2}})
	if !state.hasUpdates() {
		t.Fatal("weight update not recorded")
	}

	// No size yet: BMI stays zero.
	if got := state.updates()[0]; got.ID != 2 || got.Metric.Weight != 81.5 || got.Metric.Bmi != 0 || got.Metric.Name != "Jo" {
		t.Fatalf("unexpected weight state: %+v", got)
	}

	// Person data arrives after the weight: BMI must be recalculated.
	state.apply(cfg, &PartialMetric{Person: PersonData{Valid: true, Person: 2, Gender: "male", Age: 40, Size: 180, Activity: "normal"}})
	if got := state.updates()[0].Metric; got.Bmi < 25.15 || got.Bmi > 25.16 {
		t.Fatalf("bmi = %v, want ~25.154", got.Bmi)
	}

	// Body payload with the same timestamp merges into the same metric.
	state.apply(cfg, &PartialMetric{Body: BodyData{Valid: true, Timestamp: ts, Person: 2, Kcal: 1817, Fat: 20.2, Tbw: 59, Muscle: 44.5, Bone: 4.9}})
	got := state.updates()[0].Metric
	if got.Weight != 81.5 || got.Fat != 20.2 || got.Tbw != 59 || got.Muscle != 44.5 || got.Bone != 4.9 || got.Kcal != 1817 {
		t.Fatalf("unexpected merged metric: %+v", got)
	}

	// A newer weight keeps the last known body composition values.
	newTS := ts + 60
	state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 80, Timestamp: newTS, Person: 2}})
	got = state.updates()[0].Metric
	if got.Timestamp != newTS || got.Weight != 80 || got.Fat != 20.2 || got.Kcal != 1817 || got.Bmi == 0 {
		t.Fatalf("unexpected replaced metric: %+v", got)
	}

	// An older timestamp is ignored.
	state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 99, Timestamp: ts, Person: 2}})
	if got := state.updates()[0].Metric; got.Weight != 80 || got.Timestamp != newTS {
		t.Fatalf("older metric overwrote latest: %+v", got)
	}

	state.clearUpdates()
	if state.hasUpdates() {
		t.Fatal("updates not cleared")
	}
}

func TestScaleStateMergeDifferentTimestamps(t *testing.T) {
	cfg := validTestConfig()
	state := new(scaleState)

	state.apply(cfg, &PartialMetric{Person: PersonData{Valid: true, Person: 2, Size: 180}})
	state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 80, Timestamp: 200, Person: 2}})
	state.apply(cfg, &PartialMetric{Body: BodyData{Valid: true, Timestamp: 100, Person: 2, Kcal: 1817, Fat: 20.2, Tbw: 59, Muscle: 44.5, Bone: 4.9}})

	got := state.updates()[0].Metric
	if got.Timestamp != 200 || got.Weight != 80 || got.Fat != 20.2 || got.Bone != 4.9 || got.Bmi == 0 {
		t.Fatalf("weight and older body did not merge: %+v", got)
	}

	// A newer body record replaces the body fields and becomes the timestamp.
	state.apply(cfg, &PartialMetric{Body: BodyData{Valid: true, Timestamp: 300, Person: 2, Kcal: 1900, Fat: 25, Tbw: 55, Muscle: 42, Bone: 4.5}})
	got = state.updates()[0].Metric
	if got.Timestamp != 300 || got.Weight != 80 || got.Fat != 25 || got.Kcal != 1900 {
		t.Fatalf("newer body did not replace fields: %+v", got)
	}

	// An older body record is ignored.
	state.apply(cfg, &PartialMetric{Body: BodyData{Valid: true, Timestamp: 50, Person: 2, Fat: 10}})
	if got := state.updates()[0].Metric; got.Fat != 25 || got.Timestamp != 300 {
		t.Fatalf("older body overwrote latest: %+v", got)
	}
}

func TestScaleStateReplayDoesNotMarkUpdated(t *testing.T) {
	cfg := validTestConfig()
	state := new(scaleState)

	person := PartialMetric{Person: PersonData{Valid: true, Person: 2, Size: 180}}
	weight := PartialMetric{Weight: WeightData{Valid: true, Weight: 80, Timestamp: 200, Person: 2}}
	body := PartialMetric{Body: BodyData{Valid: true, Timestamp: 100, Person: 2, Kcal: 1817, Fat: 20.2, Tbw: 59, Muscle: 44.5, Bone: 4.9}}

	state.apply(cfg, &person)
	state.apply(cfg, &weight)
	state.apply(cfg, &body)
	state.clearUpdates()

	if state.apply(cfg, &person) || state.apply(cfg, &weight) || state.apply(cfg, &body) {
		t.Fatal("replayed history reported a change")
	}

	if state.hasUpdates() {
		t.Fatal("replayed history marked the person updated")
	}

	changedBody := body
	changedBody.Body.Fat = 21
	if !state.apply(cfg, &changedBody) || !state.hasUpdates() {
		t.Fatal("changed body value was ignored")
	}
}

func TestScaleStateInvalidPerson(t *testing.T) {
	cfg := validTestConfig()

	var state scaleState
	if state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 80, Timestamp: 1, Person: 0}}) {
		t.Fatal("person 0 accepted")
	}

	if state.apply(cfg, &PartialMetric{Weight: WeightData{Valid: true, Weight: 80, Timestamp: 1, Person: 9}}) {
		t.Fatal("person 9 accepted")
	}

	if state.hasUpdates() {
		t.Fatal("unexpected updates")
	}
}

func TestBMI(t *testing.T) {
	if got := bmi(81.5, 180); got < 25.15 || got > 25.16 {
		t.Fatalf("bmi = %v", got)
	}
}
