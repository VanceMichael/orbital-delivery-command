package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

func TestMissionActivationAuditFailureRollsBackAllState(t *testing.T) {
	ctx := context.Background()
	database, err := store.Open(ctx, filepath.Join(t.TempDir(), "activation.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := database.SeedCatalog(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("seed catalog: %v", err)
	}

	fixed := time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC)
	missions := NewMissionService(database)
	missions.now = func() time.Time { return fixed }
	principal := Principal{UserID: "operator", Role: auth.Operator}
	created, err := missions.Create(ctx, principal, "create-request", mission.CreateCommand{
		CustomerID:         "cus_demo_id",
		Name:               "SEA export mission",
		DestinationCountry: "SG",
	})
	if err != nil {
		t.Fatalf("create mission: %v", err)
	}

	_, err = database.DB().ExecContext(ctx, `
		CREATE TRIGGER reject_mission_activation_audit
		BEFORE INSERT ON audit_events
		WHEN NEW.action = 'mission.activate'
		BEGIN
			SELECT RAISE(FAIL, 'mission activation audit unavailable');
		END`)
	if err != nil {
		t.Fatalf("install audit failure trigger: %v", err)
	}
	if _, _, err := missions.Activate(ctx, principal, "failed-activation", created.ID); !errors.Is(err, platform.ErrUnavailable) {
		t.Fatalf("activate error = %v, want unavailable", err)
	}

	afterFailure, err := database.Mission(ctx, created.ID)
	if err != nil {
		t.Fatalf("load mission after failed activation: %v", err)
	}
	if afterFailure.Status != mission.Draft || afterFailure.Version != created.Version {
		t.Fatalf("mission changed after failed activation: status=%s version=%d", afterFailure.Status, afterFailure.Version)
	}
	if clearance, err := database.ComplianceByMission(ctx, created.ID); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("compliance case survived failed activation: case=%+v err=%v", clearance, err)
	}
	failedEvents, err := database.AuditEvents(ctx, audit.Filter{ObjectID: created.ID, Action: "mission.activate", Limit: 10})
	if err != nil {
		t.Fatalf("list activation audits after failure: %v", err)
	}
	if len(failedEvents) != 0 {
		t.Fatalf("activation audit survived failed activation: %+v", failedEvents)
	}

	if _, err := database.DB().ExecContext(ctx, `DROP TRIGGER reject_mission_activation_audit`); err != nil {
		t.Fatalf("remove audit failure trigger: %v", err)
	}
	activated, clearance, err := missions.Activate(ctx, principal, "retry-activation", created.ID)
	if err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	if activated.Status != mission.UnderReview || clearance.MissionID != created.ID {
		t.Fatalf("retry result: mission=%+v case=%+v", activated, clearance)
	}
	storedMission, err := database.Mission(ctx, created.ID)
	if err != nil || storedMission.Status != mission.UnderReview || storedMission.Version != created.Version+1 {
		t.Fatalf("stored mission after retry: mission=%+v err=%v", storedMission, err)
	}
	storedClearance, err := database.ComplianceByMission(ctx, created.ID)
	if err != nil || storedClearance.ID != clearance.ID {
		t.Fatalf("stored compliance after retry: case=%+v err=%v", storedClearance, err)
	}
	retryEvents, err := database.AuditEvents(ctx, audit.Filter{ObjectID: created.ID, Action: "mission.activate", Limit: 10})
	if err != nil || len(retryEvents) != 1 {
		t.Fatalf("activation audits after retry: events=%+v err=%v", retryEvents, err)
	}
}
