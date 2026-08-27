package incident

import (
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string
const (
	Open Status = "open"
	Triaged Status = "triaged"
	Mitigating Status = "mitigating"
	Resolved Status = "resolved"
)

type Severity string
const (
	Low Severity = "low"
	Medium Severity = "medium"
	High Severity = "high"
	Critical Severity = "critical"
)

type Incident struct {
	ID string
	MissionID string
	Severity Severity
	Status Status
	Summary string
	OwnerID string
	Resolution string
	OpenedAt time.Time
	UpdatedAt time.Time
	Version int64
}

func New(missionID string, severity Severity, summary string, now time.Time) (Incident, error) {
	if missionID == "" || len(strings.TrimSpace(summary)) < 8 { return Incident{}, platform.Wrap(platform.ErrInvalid, "incident.new", "mission", missionID, "mission and detailed summary required", nil) }
	if severity != Low && severity != Medium && severity != High && severity != Critical { return Incident{}, platform.Wrap(platform.ErrInvalid, "incident.new", "mission", missionID, "invalid severity", nil) }
	return Incident{MissionID:missionID, Severity:severity, Status:Open, Summary:summary, OpenedAt:now.UTC(), UpdatedAt:now.UTC(), Version:1}, nil
}

func (i Incident) Transition(to Status, actor, resolution string, now time.Time) (Incident, error) {
	valid := (i.Status == Open && to == Triaged) || (i.Status == Triaged && to == Mitigating) || (i.Status == Mitigating && to == Resolved)
	if !valid { return Incident{}, platform.Wrap(platform.ErrInvalidState, "incident.transition", "incident", i.ID, fmt.Sprintf("cannot move from %s to %s", i.Status, to), nil) }
	if actor == "" { return Incident{}, platform.Wrap(platform.ErrInvalid, "incident.transition", "incident", i.ID, "owner required", nil) }
	if to == Resolved && len(strings.TrimSpace(resolution)) < 8 { return Incident{}, platform.Wrap(platform.ErrInvalid, "incident.transition", "incident", i.ID, "resolution required", nil) }
	i.Status, i.OwnerID, i.Resolution, i.UpdatedAt, i.Version = to, actor, resolution, now.UTC(), i.Version+1
	return i, nil
}

func BlocksDelivery(values []Incident) bool {
	for _, value := range values { if (value.Severity == High || value.Severity == Critical) && value.Status != Resolved { return true } }
	return false
}
