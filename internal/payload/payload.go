package payload

import (
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string

const (
	Draft Status = "draft"
	Frozen Status = "frozen"
	Approved Status = "approved"
	Superseded Status = "superseded"
)

type Revision struct {
	ID string
	MissionID string
	Number int
	Status Status
	ManifestDigest string
	MassGrams int64
	PowerMilliwatts int64
	Version int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewRevision(missionID string, number int, digest string, mass, power int64, now time.Time) (Revision, error) {
	if strings.TrimSpace(missionID) == "" || number < 1 { return Revision{}, platform.Wrap(platform.ErrInvalid, "payload.new", "mission", missionID, "mission and positive revision number required", nil) }
	if len(strings.TrimSpace(digest)) < 16 { return Revision{}, platform.Wrap(platform.ErrInvalid, "payload.new", "mission", missionID, "manifest digest is invalid", nil) }
	if mass <= 0 || power <= 0 { return Revision{}, platform.Wrap(platform.ErrInvalid, "payload.new", "mission", missionID, "mass and power must be positive", nil) }
	return Revision{MissionID:missionID, Number:number, Status:Draft, ManifestDigest:digest, MassGrams:mass, PowerMilliwatts:power, Version:1, CreatedAt:now.UTC(), UpdatedAt:now.UTC()}, nil
}

func (r Revision) Transition(to Status, now time.Time) (Revision, error) {
	valid := (r.Status == Draft && to == Frozen) || (r.Status == Frozen && to == Approved) || (r.Status == Approved && to == Superseded)
	if !valid { return Revision{}, platform.Wrap(platform.ErrInvalidState, "payload.transition", "revision", r.ID, fmt.Sprintf("cannot move from %s to %s", r.Status, to), nil) }
	r.Status, r.UpdatedAt = to, now.UTC()
	r.Version++
	return r, nil
}

func (r Revision) Fits(maxMass, maxPower int64) error {
	if r.MassGrams > maxMass { return platform.Wrap(platform.ErrCapacity, "payload.fit", "revision", r.ID, "mass exceeds launch resource", nil) }
	if r.PowerMilliwatts > maxPower { return platform.Wrap(platform.ErrCapacity, "payload.fit", "revision", r.ID, "power exceeds integration capacity", nil) }
	return nil
}

func NextNumber(revisions []Revision) int {
	max := 0
	for _, revision := range revisions { if revision.Number > max { max = revision.Number } }
	return max + 1
}
