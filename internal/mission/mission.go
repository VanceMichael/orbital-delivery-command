package mission

import (
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string

const (
	Draft Status = "draft"
	UnderReview Status = "under_review"
	Active Status = "active"
	Integrating Status = "integrating"
	ReadyToLaunch Status = "ready_to_launch"
	Launched Status = "launched"
	Delivered Status = "delivered"
	Cancelled Status = "cancelled"
)

type Mission struct {
	ID string
	CustomerID string
	Name string
	DestinationCountry string
	Status Status
	CurrentPayloadRevisionID string
	Version int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreateCommand struct {
	CustomerID string
	Name string
	DestinationCountry string
}

func (c CreateCommand) Validate() error {
	if strings.TrimSpace(c.CustomerID) == "" { return platform.Wrap(platform.ErrInvalid, "mission.create", "customer", "", "customer is required", nil) }
	if len(strings.TrimSpace(c.Name)) < 3 { return platform.Wrap(platform.ErrInvalid, "mission.create", "mission", "", "name is too short", nil) }
	if len(strings.TrimSpace(c.DestinationCountry)) != 2 { return platform.Wrap(platform.ErrInvalid, "mission.create", "mission", "", "destination must be ISO alpha-2", nil) }
	return nil
}

func CanTransition(from, to Status) bool {
	allowed := map[Status]map[Status]bool{
		Draft: {UnderReview:true, Cancelled:true},
		UnderReview: {Active:true, Cancelled:true},
		Active: {Integrating:true, Cancelled:true},
		Integrating: {ReadyToLaunch:true, Cancelled:true},
		ReadyToLaunch: {Launched:true, Cancelled:true},
		Launched: {Delivered:true},
	}
	return allowed[from][to]
}

func (m Mission) Transition(to Status, now time.Time) (Mission, error) {
	if !CanTransition(m.Status, to) {
		return Mission{}, platform.Wrap(platform.ErrInvalidState, "mission.transition", "mission", m.ID, fmt.Sprintf("cannot move from %s to %s", m.Status, to), nil)
	}
	m.Status = to
	m.Version++
	m.UpdatedAt = now.UTC()
	return m, nil
}

func (m Mission) RequiresExportClearance() bool {
	return m.DestinationCountry != "CN"
}

func (m Mission) ValidateLaunchReadiness(complianceApproved, payloadApproved, windowReserved, resourceReserved bool) error {
	if m.Status != Integrating { return platform.Wrap(platform.ErrInvalidState, "mission.launch_readiness", "mission", m.ID, "mission is not integrating", nil) }
	missing := make([]string, 0, 4)
	if !complianceApproved { missing = append(missing, "export clearance") }
	if !payloadApproved { missing = append(missing, "payload approval") }
	if !windowReserved { missing = append(missing, "integration window") }
	if !resourceReserved { missing = append(missing, "launch resource") }
	if len(missing) > 0 { return platform.Wrap(platform.ErrConflict, "mission.launch_readiness", "mission", m.ID, "missing "+strings.Join(missing, ", "), nil) }
	return nil
}
