package compliance

import (
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string

const (
	Pending Status = "pending"
	InReview Status = "in_review"
	Approved Status = "approved"
	Rejected Status = "rejected"
	Expired Status = "expired"
)

type Case struct {
	ID string
	MissionID string
	DestinationCountry string
	Status Status
	ReviewerID string
	DecisionReason string
	ExpiresAt *time.Time
	Version int64
	UpdatedAt time.Time
}

type Evidence struct {
	ID string
	CaseID string
	Kind string
	Digest string
	SubmittedBy string
	CreatedAt time.Time
}

func (c Case) BeginReview(reviewer string, now time.Time) (Case, error) {
	if c.Status != Pending { return Case{}, platform.Wrap(platform.ErrInvalidState, "compliance.begin_review", "case", c.ID, "only pending cases can be reviewed", nil) }
	if strings.TrimSpace(reviewer) == "" { return Case{}, platform.Wrap(platform.ErrInvalid, "compliance.begin_review", "case", c.ID, "reviewer required", nil) }
	c.Status, c.ReviewerID, c.UpdatedAt = InReview, reviewer, now.UTC()
	c.Version++
	return c, nil
}

func (c Case) Decide(approved bool, reason string, validity time.Duration, now time.Time) (Case, error) {
	if c.Status != InReview { return Case{}, platform.Wrap(platform.ErrInvalidState, "compliance.decide", "case", c.ID, "case is not in review", nil) }
	if strings.TrimSpace(reason) == "" { return Case{}, platform.Wrap(platform.ErrInvalid, "compliance.decide", "case", c.ID, "decision reason required", nil) }
	c.DecisionReason, c.UpdatedAt = reason, now.UTC()
	if approved {
		if validity <= 0 { return Case{}, platform.Wrap(platform.ErrInvalid, "compliance.decide", "case", c.ID, "approval validity must be positive", nil) }
		expires := now.UTC().Add(validity)
		c.Status, c.ExpiresAt = Approved, &expires
	} else { c.Status, c.ExpiresAt = Rejected, nil }
	c.Version++
	return c, nil
}

func (c Case) Effective(at time.Time) error {
	if c.Status != Approved { return platform.Wrap(platform.ErrConflict, "compliance.effective", "case", c.ID, fmt.Sprintf("status is %s", c.Status), nil) }
	if c.ExpiresAt == nil || !at.Before(*c.ExpiresAt) { return platform.Wrap(platform.ErrExpired, "compliance.effective", "case", c.ID, "approval expired", nil) }
	return nil
}

func NewEvidence(caseID, kind, digest, actor string, now time.Time) (Evidence, error) {
	if caseID == "" || kind == "" || len(digest) < 16 || actor == "" { return Evidence{}, platform.Wrap(platform.ErrInvalid, "compliance.evidence", "case", caseID, "incomplete evidence", nil) }
	return Evidence{CaseID:caseID, Kind:kind, Digest:digest, SubmittedBy:actor, CreatedAt:now.UTC()}, nil
}
