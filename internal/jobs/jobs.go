package jobs

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string
const (
	Queued Status = "queued"
	Running Status = "running"
	RetryWait Status = "retry_wait"
	Succeeded Status = "succeeded"
	Failed Status = "failed"
	Cancelled Status = "cancelled"
)

type Job struct {
	ID string
	Kind string
	ObjectID string
	Payload json.RawMessage
	Status Status
	Attempts int
	MaxAttempts int
	AvailableAt time.Time
	LeaseOwner string
	LeaseUntil *time.Time
	LastError string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func New(kind, objectID string, payload any, maxAttempts int, now time.Time) (Job, error) {
	if kind == "" || objectID == "" || maxAttempts < 1 { return Job{}, platform.Wrap(platform.ErrInvalid, "jobs.new", "job", "", "kind, object and attempts required", nil) }
	encoded, err := json.Marshal(payload)
	if err != nil { return Job{}, platform.Wrap(platform.ErrInvalid, "jobs.new", "job", "", "invalid payload", err) }
	return Job{Kind:kind, ObjectID:objectID, Payload:encoded, Status:Queued, MaxAttempts:maxAttempts, AvailableAt:now.UTC(), CreatedAt:now.UTC(), UpdatedAt:now.UTC()}, nil
}

func (j Job) Lease(owner string, duration time.Duration, now time.Time) (Job, error) {
	if owner == "" || duration <= 0 { return Job{}, platform.Wrap(platform.ErrInvalid, "jobs.lease", "job", j.ID, "owner and duration required", nil) }
	if j.Status != Queued && j.Status != RetryWait { return Job{}, platform.Wrap(platform.ErrInvalidState, "jobs.lease", "job", j.ID, fmt.Sprintf("status %s not leasable", j.Status), nil) }
	if now.Before(j.AvailableAt) { return Job{}, platform.Wrap(platform.ErrConflict, "jobs.lease", "job", j.ID, "job is not available", nil) }
	until := now.UTC().Add(duration)
	j.Status, j.LeaseOwner, j.LeaseUntil, j.UpdatedAt = Running, owner, &until, now.UTC()
	j.Attempts++
	return j, nil
}

func (j Job) Fail(owner string, cause error, baseBackoff time.Duration, now time.Time) (Job, error) {
	if j.Status != Running || j.LeaseOwner != owner { return Job{}, platform.Wrap(platform.ErrConflict, "jobs.fail", "job", j.ID, "lease ownership mismatch", nil) }
	j.LastError, j.LeaseOwner, j.LeaseUntil, j.UpdatedAt = cause.Error(), "", nil, now.UTC()
	if j.Attempts >= j.MaxAttempts { j.Status = Failed; return j, nil }
	j.Status = RetryWait
	j.AvailableAt = now.UTC().Add(baseBackoff * time.Duration(1<<(j.Attempts-1)))
	return j, nil
}

func (j Job) Succeed(owner string, now time.Time) (Job, error) {
	if j.Status != Running || j.LeaseOwner != owner { return Job{}, platform.Wrap(platform.ErrConflict, "jobs.succeed", "job", j.ID, "lease ownership mismatch", nil) }
	j.Status, j.LeaseOwner, j.LeaseUntil, j.UpdatedAt = Succeeded, "", nil, now.UTC()
	return j, nil
}
