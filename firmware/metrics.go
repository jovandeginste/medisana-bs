package main

// BodyMetric is a single complete measurement for a person.
type BodyMetric struct {
	Timestamp int64
	Name      string
	Weight    float32
	Fat       float32
	Muscle    float32
	Bone      float32
	Tbw       float32
	Kcal      int
	Bmi       float32
}

type personState struct {
	Gender   string
	Age      int
	Size     int
	Activity string

	Metric          BodyMetric
	Has             bool
	Updated         bool
	hasWeight       bool
	weightTimestamp int64
	hasBody         bool
	bodyTimestamp   int64
}

// scaleState merges partial scale payloads into the latest measurement per person.
// Weight and body records carry independent timestamps, so keep the latest
// weight and the latest body composition independently and combine them.
type scaleState struct {
	people [maxPersonID]personState
}

func (s *scaleState) person(id int) *personState {
	if id < 1 || id > maxPersonID {
		return nil
	}

	return &s.people[id-1]
}

// apply merges a decoded payload into the state and reports whether it changed anything.
func (s *scaleState) apply(cfg Config, pm *PartialMetric) bool {
	if pm == nil {
		return false
	}

	changed := false

	if pm.Person.Valid {
		if p := s.person(pm.Person.Person); p != nil {
			name := cfg.PersonName(pm.Person.Person)
			personChanged := p.Gender != pm.Person.Gender ||
				p.Age != pm.Person.Age ||
				p.Size != pm.Person.Size ||
				p.Activity != pm.Person.Activity

			p.Gender = pm.Person.Gender
			p.Age = pm.Person.Age
			p.Size = pm.Person.Size
			p.Activity = pm.Person.Activity

			if p.hasWeight {
				oldBmi := p.Metric.Bmi
				oldName := p.Metric.Name
				if p.Metric.Weight > 0 && p.Size > 0 {
					p.Metric.Bmi = bmi(p.Metric.Weight, p.Size)
				}

				p.Metric.Name = name
				p.Has = true
				if personChanged || p.Metric.Bmi != oldBmi || p.Metric.Name != oldName {
					p.Updated = true
					changed = true
				}
			}
		}
	}

	if pm.Weight.Valid {
		if p := s.person(pm.Weight.Person); p != nil {
			ts := pm.Weight.Timestamp
			if !p.hasWeight || ts > p.weightTimestamp ||
				(ts == p.weightTimestamp && p.Metric.Weight != pm.Weight.Weight) {
				p.hasWeight = true
				p.weightTimestamp = ts
				p.Has = true
				p.Metric.Weight = pm.Weight.Weight
				p.Metric.Name = cfg.PersonName(pm.Weight.Person)
				if pm.Weight.Weight > 0 && p.Size > 0 {
					p.Metric.Bmi = bmi(pm.Weight.Weight, p.Size)
				}

				if !p.hasBody || p.Metric.Timestamp < ts {
					p.Metric.Timestamp = ts
				}

				p.Updated = true
				changed = true
			}
		}
	}

	if pm.Body.Valid {
		if p := s.person(pm.Body.Person); p != nil {
			ts := pm.Body.Timestamp
			sameBody := p.hasBody &&
				p.Metric.Kcal == pm.Body.Kcal &&
				p.Metric.Fat == pm.Body.Fat &&
				p.Metric.Tbw == pm.Body.Tbw &&
				p.Metric.Muscle == pm.Body.Muscle &&
				p.Metric.Bone == pm.Body.Bone
			if !p.hasBody || ts > p.bodyTimestamp ||
				(ts == p.bodyTimestamp && !sameBody) {
				p.hasBody = true
				p.bodyTimestamp = ts
				p.Has = true
				p.Metric.Kcal = pm.Body.Kcal
				p.Metric.Fat = pm.Body.Fat
				p.Metric.Tbw = pm.Body.Tbw
				p.Metric.Muscle = pm.Body.Muscle
				p.Metric.Bone = pm.Body.Bone
				p.Metric.Name = cfg.PersonName(pm.Body.Person)

				if !p.hasWeight || p.Metric.Timestamp < ts {
					p.Metric.Timestamp = ts
				}

				p.Updated = true
				changed = true
			}
		}
	}

	return changed
}

type pendingUpdate struct {
	ID     int
	Metric BodyMetric
}

// updates returns the people with unpublished changes.
func (s *scaleState) updates() []pendingUpdate {
	updates := make([]pendingUpdate, 0, maxPersonID)

	for i := range s.people {
		if s.people[i].Updated && s.people[i].Has {
			updates = append(updates, pendingUpdate{ID: i + 1, Metric: s.people[i].Metric})
		}
	}

	return updates
}

func (s *scaleState) hasUpdates() bool {
	for i := range s.people {
		if s.people[i].Updated {
			return true
		}
	}

	return false
}

func (s *scaleState) clearUpdates() {
	for i := range s.people {
		s.people[i].Updated = false
	}
}

func bmi(weight float32, size int) float32 {
	height := float64(size) / 100

	return weight / float32(height*height)
}
