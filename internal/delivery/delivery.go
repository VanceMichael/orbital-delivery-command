package delivery

import (
	"fmt"
	"sort"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string
const (
	Pending Status = "pending"
	Ready Status = "ready"
	Completed Status = "completed"
	Blocked Status = "blocked"
)

type Milestone struct {
	ID string
	MissionID string
	Code string
	Position int
	Status Status
	DueAt time.Time
	CompletedAt *time.Time
	Version int64
}

func (m Milestone) MarkReady(prior []Milestone) (Milestone, error) {
	if m.Status != Pending && m.Status != Blocked { return Milestone{}, platform.Wrap(platform.ErrInvalidState, "milestone.ready", "milestone", m.ID, "milestone cannot become ready", nil) }
	for _, item := range prior {
		if item.Position < m.Position && item.Status != Completed { return Milestone{}, platform.Wrap(platform.ErrConflict, "milestone.ready", "milestone", m.ID, fmt.Sprintf("prior milestone %s incomplete", item.Code), nil) }
	}
	m.Status, m.Version = Ready, m.Version+1
	return m, nil
}

func (m Milestone) Complete(now time.Time) (Milestone, error) {
	if m.Status != Ready { return Milestone{}, platform.Wrap(platform.ErrInvalidState, "milestone.complete", "milestone", m.ID, "milestone is not ready", nil) }
	at := now.UTC()
	m.Status, m.CompletedAt, m.Version = Completed, &at, m.Version+1
	return m, nil
}

func Ordered(values []Milestone) []Milestone {
	result := append([]Milestone(nil), values...)
	sort.Slice(result, func(i,j int) bool { if result[i].Position == result[j].Position { return result[i].ID < result[j].ID }; return result[i].Position < result[j].Position })
	return result
}

func AllCompleted(values []Milestone) bool {
	if len(values) == 0 { return false }
	for _, value := range values { if value.Status != Completed { return false } }
	return true
}
