package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Status string
const (
	Pending Status = "pending"
	Accepted Status = "accepted"
	Rejected Status = "rejected"
)

type Acceptance struct {
	ID string
	MissionID string
	SequenceStart int64
	SequenceEnd int64
	PacketCount int64
	PayloadDigest string
	Status Status
	AcceptedBy string
	AcceptedAt *time.Time
	Reason string
	Version int64
}

func Digest(payload []byte) string { sum := sha256.Sum256(payload); return hex.EncodeToString(sum[:]) }

func New(missionID string, start, end, count int64, digest string) (Acceptance, error) {
	if missionID == "" || start < 0 || end < start || count != end-start+1 { return Acceptance{}, platform.Wrap(platform.ErrInvalid, "telemetry.new", "mission", missionID, "invalid contiguous sequence", nil) }
	if len(strings.TrimSpace(digest)) != 64 { return Acceptance{}, platform.Wrap(platform.ErrInvalid, "telemetry.new", "mission", missionID, "invalid SHA-256 digest", nil) }
	return Acceptance{MissionID:missionID, SequenceStart:start, SequenceEnd:end, PacketCount:count, PayloadDigest:digest, Status:Pending, Version:1}, nil
}

func (a Acceptance) Decide(actor string, accepted bool, reason string, now time.Time) (Acceptance, error) {
	if a.Status != Pending { return Acceptance{}, platform.Wrap(platform.ErrInvalidState, "telemetry.decide", "acceptance", a.ID, "already decided", nil) }
	if actor == "" { return Acceptance{}, platform.Wrap(platform.ErrInvalid, "telemetry.decide", "acceptance", a.ID, "actor required", nil) }
	if !accepted && strings.TrimSpace(reason) == "" { return Acceptance{}, platform.Wrap(platform.ErrInvalid, "telemetry.decide", "acceptance", a.ID, "rejection reason required", nil) }
	at := now.UTC()
	a.AcceptedBy, a.AcceptedAt, a.Reason, a.Version = actor, &at, reason, a.Version+1
	if accepted { a.Status = Accepted } else { a.Status = Rejected }
	return a, nil
}

func Contiguous(previous *Acceptance, next Acceptance) error {
	if previous == nil { return nil }
	if previous.MissionID != next.MissionID || previous.SequenceEnd+1 != next.SequenceStart { return platform.Wrap(platform.ErrConflict, "telemetry.contiguous", "mission", next.MissionID, "telemetry sequence has a gap or crosses missions", nil) }
	return nil
}
