package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/handover"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

func TestHandoverDecisionFailurePreservesItemAndBatch(t *testing.T) {
	database := serviceStore(t)
	ctx := context.Background()
	createdAt := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Hour)

	if _, err := database.DB().ExecContext(ctx, `INSERT INTO customers(id,legal_name,country_code,external_ref,active,created_at) VALUES(?,?,?,?,?,?)`, "cus-handover", "Handover Customer", "SG", "handover-customer", true, createdAt.Format(time.RFC3339Nano)); err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	missionValue := mission.Mission{ID: "mis-handover", CustomerID: "cus-handover", Name: "Partner handover", DestinationCountry: "SG", Status: mission.Delivered, Version: 8, CreatedAt: createdAt, UpdatedAt: updatedAt}
	batch := handover.Batch{ID: "hdb-atomic", MissionID: missionValue.ID, PartnerCode: "ORBITAL-PARTNER", Status: handover.BatchReviewing, ExpectedItems: 2, Version: 2, CreatedAt: createdAt, UpdatedAt: updatedAt}
	item := handover.Item{ID: "hdi-decision", BatchID: batch.ID, ExternalRef: "export-certificate", Kind: "certificate", Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Status: handover.ItemPending, Version: 1, CreatedAt: createdAt, UpdatedAt: updatedAt}
	remaining := handover.Item{ID: "hdi-remaining", BatchID: batch.ID, ExternalRef: "delivery-manifest", Kind: "manifest", Digest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Status: handover.ItemPending, Version: 1, CreatedAt: createdAt, UpdatedAt: updatedAt}
	if err := database.Transact(ctx, func(tx *sql.Tx) error {
		if err := store.InsertMission(ctx, tx, missionValue); err != nil {
			return err
		}
		if err := store.InsertHandoverBatch(ctx, tx, batch); err != nil {
			return err
		}
		if err := store.InsertHandoverItem(ctx, tx, item); err != nil {
			return err
		}
		return store.InsertHandoverItem(ctx, tx, remaining)
	}); err != nil {
		t.Fatalf("seed handover: %v", err)
	}

	if _, err := database.DB().ExecContext(ctx, `CREATE TRIGGER fail_handover_batch_decision BEFORE UPDATE ON handover_batches WHEN NEW.accepted_items > OLD.accepted_items BEGIN SELECT RAISE(ABORT, 'forced handover batch update failure'); END`); err != nil {
		t.Fatalf("install failure trigger: %v", err)
	}
	handoverService := NewHandoverService(database)
	handoverService.now = func() time.Time { return updatedAt.Add(time.Minute) }
	principal := Principal{UserID: "mission-controller", Role: auth.MissionController}
	if _, _, err := handoverService.DecideItem(ctx, principal, "request-failed", item.ID, true, ""); err == nil {
		t.Fatal("decision succeeded while the batch update was forced to fail")
	}

	storedItem, err := database.HandoverItem(ctx, item.ID)
	if err != nil {
		t.Fatalf("load item after failure: %v", err)
	}
	if storedItem.Status != handover.ItemPending || storedItem.Version != item.Version || storedItem.AcceptedAt != nil {
		t.Fatalf("item changed after failed decision: %+v", storedItem)
	}
	storedBatch, err := database.HandoverBatch(ctx, batch.ID)
	if err != nil {
		t.Fatalf("load batch after failure: %v", err)
	}
	if storedBatch.AcceptedItems != 0 || storedBatch.RejectedItems != 0 || storedBatch.Version != batch.Version {
		t.Fatalf("batch changed after failed decision: %+v", storedBatch)
	}
	events, err := database.AuditEvents(ctx, audit.Filter{Action: "handover.item.decide", ObjectID: item.ID, Limit: 10})
	if err != nil {
		t.Fatalf("query audit after failure: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("decision audit persisted after failure: %+v", events)
	}

	if _, err := database.DB().ExecContext(ctx, `DROP TRIGGER fail_handover_batch_decision`); err != nil {
		t.Fatalf("remove failure trigger: %v", err)
	}
	if _, _, err := handoverService.DecideItem(ctx, principal, "request-retry", item.ID, true, ""); err != nil {
		t.Fatalf("retry decision: %v", err)
	}
	storedItem, err = database.HandoverItem(ctx, item.ID)
	if err != nil || storedItem.Status != handover.ItemAccepted || storedItem.Version != item.Version+1 || storedItem.AcceptedAt == nil {
		t.Fatalf("stored item after retry: %+v err=%v", storedItem, err)
	}
	storedBatch, err = database.HandoverBatch(ctx, batch.ID)
	if err != nil || storedBatch.AcceptedItems != 1 || storedBatch.RejectedItems != 0 || storedBatch.Version != batch.Version+1 {
		t.Fatalf("stored batch after retry: %+v err=%v", storedBatch, err)
	}
	events, err = database.AuditEvents(ctx, audit.Filter{Action: "handover.item.decide", ObjectID: item.ID, Limit: 10})
	if err != nil || len(events) != 1 {
		t.Fatalf("decision audits after retry: %+v err=%v", events, err)
	}
}
