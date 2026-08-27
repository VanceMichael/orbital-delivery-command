package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestReservationCapacityFailureLeavesNoStateAndCanRetry(t *testing.T) {
	database := serviceStore(t)
	ctx := context.Background()
	fixed := time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC)
	principal := Principal{UserID: "controller-private", Role: auth.MissionController}

	missions := NewMissionService(database)
	missions.now = func() time.Time { return fixed }
	created, err := missions.Create(ctx, principal, "mission-private", mission.CreateCommand{
		CustomerID:         "cus_demo_id",
		Name:               "capacity retry mission",
		DestinationCountry: "SG",
	})
	if err != nil {
		t.Fatalf("create mission: %v", err)
	}

	operations := NewOperationsService(database)
	operations.now = func() time.Time { return fixed }
	revision, err := operations.AddPayloadRevision(ctx, principal, "payload-private", created.ID, "manifest-private-0001", 100_000, 200_000)
	if err != nil {
		t.Fatalf("create payload revision: %v", err)
	}
	if _, err := database.DB().ExecContext(ctx, `UPDATE payload_revisions SET status='approved' WHERE id=?`, revision.ID); err != nil {
		t.Fatalf("approve payload revision: %v", err)
	}
	if _, err := database.DB().ExecContext(ctx, `UPDATE launch_resources SET reserved=capacity WHERE id='launch_lm8_demo'`); err != nil {
		t.Fatalf("fill launch resource: %v", err)
	}

	resources := NewResourceService(database)
	resources.now = func() time.Time { return fixed }
	command := ReservationCommand{
		MissionID:         created.ID,
		PayloadRevisionID: revision.ID,
		WindowID:          "win_beijing_a",
		LaunchResourceID:  "launch_lm8_demo",
		IdempotencyKey:    "reservation-private-key",
		RequestHash:       "reservation-private-hash",
	}
	if _, err := resources.Reserve(ctx, principal, "reservation-private", command); !errors.Is(err, platform.ErrCapacity) {
		t.Fatalf("full launch resource should return capacity conflict, got %v", err)
	}

	windowAfterFailure, err := database.Window(ctx, command.WindowID)
	if err != nil {
		t.Fatalf("read window after failed reservation: %v", err)
	}
	if windowAfterFailure.Reserved != 0 || windowAfterFailure.Status != "open" || windowAfterFailure.Version != 1 {
		t.Errorf("failed reservation changed window: %+v", windowAfterFailure)
	}
	var idempotencyAfterFailure int
	if err := database.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM idempotency_keys WHERE scope=? AND key=?`, "reservation:"+created.ID, command.IdempotencyKey).Scan(&idempotencyAfterFailure); err != nil {
		t.Fatalf("count idempotency after failure: %v", err)
	}
	if idempotencyAfterFailure != 0 {
		t.Errorf("failed reservation left %d idempotency record(s)", idempotencyAfterFailure)
	}
	var reservationsAfterFailure int
	if err := database.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_reservations WHERE mission_id=?`, created.ID).Scan(&reservationsAfterFailure); err != nil {
		t.Fatalf("count reservations after failure: %v", err)
	}
	if reservationsAfterFailure != 0 {
		t.Errorf("failed reservation left %d reservation record(s)", reservationsAfterFailure)
	}
	eventsAfterFailure, err := database.AuditEvents(ctx, audit.Filter{Action: "resource.reserve", ObjectID: created.ID, Limit: 10})
	if err != nil {
		t.Fatalf("read reservation audit after failure: %v", err)
	}
	if len(eventsAfterFailure) != 0 {
		t.Errorf("failed reservation left %d audit event(s)", len(eventsAfterFailure))
	}

	if _, err := database.DB().ExecContext(ctx, `UPDATE launch_resources SET reserved=0 WHERE id='launch_lm8_demo'`); err != nil {
		t.Fatalf("release launch capacity: %v", err)
	}
	reservation, err := resources.Reserve(ctx, principal, "reservation-private-retry", command)
	if err != nil {
		t.Fatalf("retry with the same business request: %v", err)
	}
	if reservation.MissionID != created.ID || reservation.WindowID != command.WindowID || reservation.LaunchResourceID != command.LaunchResourceID {
		t.Errorf("retry returned incomplete reservation: %+v", reservation)
	}

	windowAfterSuccess, err := database.Window(ctx, command.WindowID)
	if err != nil {
		t.Fatalf("read window after successful retry: %v", err)
	}
	launchAfterSuccess, err := database.LaunchResource(ctx, command.LaunchResourceID)
	if err != nil {
		t.Fatalf("read launch resource after successful retry: %v", err)
	}
	if windowAfterSuccess.Reserved != 1 || windowAfterSuccess.Version != 2 || launchAfterSuccess.Reserved != 1 || launchAfterSuccess.Version != 2 {
		t.Errorf("successful retry did not reserve both resources: window=%+v launch=%+v", windowAfterSuccess, launchAfterSuccess)
	}
	var reservationCount int
	if err := database.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_reservations WHERE mission_id=?`, created.ID).Scan(&reservationCount); err != nil {
		t.Fatalf("count successful reservations: %v", err)
	}
	if reservationCount != 1 {
		t.Errorf("successful retry created %d reservations", reservationCount)
	}
	claim, err := database.Idempotency(ctx, "reservation:"+created.ID, command.IdempotencyKey)
	if err != nil {
		t.Fatalf("read completed idempotency record: %v", err)
	}
	if claim.ResponseCode != 201 || string(claim.ResponseBody) != reservation.ID {
		t.Errorf("successful retry left incomplete idempotency response: %+v", claim)
	}
	eventsAfterSuccess, err := database.AuditEvents(ctx, audit.Filter{Action: "resource.reserve", ObjectID: created.ID, Limit: 10})
	if err != nil {
		t.Fatalf("read reservation audit after success: %v", err)
	}
	if len(eventsAfterSuccess) != 1 {
		t.Errorf("successful retry created %d reservation audit events", len(eventsAfterSuccess))
	}
}
