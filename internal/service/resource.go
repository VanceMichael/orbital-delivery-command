package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/resource"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type ReservationCommand struct{MissionID,PayloadRevisionID,WindowID,LaunchResourceID,IdempotencyKey,RequestHash string}
type ResourceService struct{store *store.Store;now func()time.Time}
func NewResourceService(database *store.Store)*ResourceService{return &ResourceService{store:database,now:time.Now}}

func (s *ResourceService) Reserve(ctx context.Context,principal Principal,requestID string,command ReservationCommand)(resource.Reservation,error){if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return resource.Reservation{},err};revision,err:=s.store.Payload(ctx,command.PayloadRevisionID);if err!=nil{return resource.Reservation{},err};window,err:=s.store.Window(ctx,command.WindowID);if err!=nil{return resource.Reservation{},err};launch,err:=s.store.LaunchResource(ctx,command.LaunchResourceID);if err!=nil{return resource.Reservation{},err};if revision.MissionID!=command.MissionID{return resource.Reservation{},fmtConflict("payload belongs to another mission")};if err:=revision.Fits(launch.MaxMassGrams,launch.MaxPowerMilliwatts);err!=nil{return resource.Reservation{},err};if err:=resource.ValidatePair(window,launch);err!=nil{return resource.Reservation{},err};now:=s.now().UTC();value:=resource.Reservation{ID:store.NewID("res"),MissionID:command.MissionID,PayloadRevisionID:command.PayloadRevisionID,WindowID:command.WindowID,LaunchResourceID:command.LaunchResourceID,Status:"reserved",CreatedAt:now};event,_:=audit.New(principal.UserID,requestID,"resource.reserve","mission",command.MissionID,"success",map[string]any{"window_id":window.ID,"launch_resource_id":launch.ID},now);claim:=store.IdempotencyRecord{Scope:"reservation:"+command.MissionID,Key:command.IdempotencyKey,RequestHash:command.RequestHash,CreatedAt:now,ExpiresAt:now.Add(24*time.Hour)};err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=s.store.ClaimIdempotency(ctx,tx,claim);err!=nil{return err};if err:=store.ReserveWindow(ctx,tx,window.ID,window.Version);err!=nil{return err};if err:=store.ReserveLaunch(ctx,tx,launch.ID,launch.Version,revision.MassGrams,revision.PowerMilliwatts);err!=nil{return err};if err:=store.InsertReservation(ctx,tx,value);err!=nil{return err};if err:=store.InsertAudit(ctx,tx,event);err!=nil{return err};return s.store.CompleteIdempotency(ctx,tx,claim.Scope,claim.Key,201,[]byte(value.ID))});return value,err}
