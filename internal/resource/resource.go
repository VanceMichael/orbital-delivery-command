package resource

import (
	"fmt"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type WindowStatus string
const (
	WindowOpen WindowStatus = "open"
	WindowReserved WindowStatus = "reserved"
	WindowClosed WindowStatus = "closed"
)

type IntegrationWindow struct {
	ID string
	Site string
	Bay string
	StartsAt time.Time
	EndsAt time.Time
	Capacity int
	Reserved int
	Status WindowStatus
	Version int64
}

type LaunchResource struct {
	ID string
	Provider string
	Vehicle string
	LaunchAt time.Time
	MaxMassGrams int64
	MaxPowerMilliwatts int64
	Capacity int
	Reserved int
	Version int64
}

type Reservation struct {
	ID string
	MissionID string
	PayloadRevisionID string
	WindowID string
	LaunchResourceID string
	Status string
	CreatedAt time.Time
	ReleasedAt *time.Time
}

func NewWindow(id, site, bay string, start, end time.Time, capacity int) (IntegrationWindow, error) {
	if id == "" || site == "" || bay == "" || !start.Before(end) || capacity < 1 { return IntegrationWindow{}, platform.Wrap(platform.ErrInvalid, "resource.window", "window", id, "invalid window", nil) }
	return IntegrationWindow{ID:id, Site:site, Bay:bay, StartsAt:start.UTC(), EndsAt:end.UTC(), Capacity:capacity, Status:WindowOpen, Version:1}, nil
}

func (w IntegrationWindow) Overlaps(other IntegrationWindow) bool {
	return w.Site == other.Site && w.Bay == other.Bay && w.StartsAt.Before(other.EndsAt) && other.StartsAt.Before(w.EndsAt)
}

func (w IntegrationWindow) Reserve() (IntegrationWindow, error) {
	if w.Status == WindowClosed { return IntegrationWindow{}, platform.Wrap(platform.ErrConflict, "resource.reserve_window", "window", w.ID, "window closed", nil) }
	if w.Reserved >= w.Capacity { return IntegrationWindow{}, platform.Wrap(platform.ErrCapacity, "resource.reserve_window", "window", w.ID, "window capacity exhausted", nil) }
	w.Reserved++
	if w.Reserved == w.Capacity { w.Status = WindowReserved }
	w.Version++
	return w, nil
}

func (r LaunchResource) Reserve(mass, power int64) (LaunchResource, error) {
	if mass > r.MaxMassGrams || power > r.MaxPowerMilliwatts { return LaunchResource{}, platform.Wrap(platform.ErrCapacity, "resource.reserve_launch", "launch_resource", r.ID, "payload exceeds resource envelope", nil) }
	if r.Reserved >= r.Capacity { return LaunchResource{}, platform.Wrap(platform.ErrCapacity, "resource.reserve_launch", "launch_resource", r.ID, "launch capacity exhausted", nil) }
	r.Reserved++
	r.Version++
	return r, nil
}

func ValidatePair(window IntegrationWindow, launch LaunchResource) error {
	if window.EndsAt.After(launch.LaunchAt) { return platform.Wrap(platform.ErrConflict, "resource.validate_pair", "window", window.ID, fmt.Sprintf("integration ends after launch %s", launch.LaunchAt.UTC().Format(time.RFC3339)), nil) }
	return nil
}
