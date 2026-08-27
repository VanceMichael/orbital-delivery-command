package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/delivery"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
	"github.com/VanceMichael/orbital-delivery-command/internal/telemetry"
)

type DeliveryService struct{store *store.Store;now func()time.Time}
func NewDeliveryService(database *store.Store)*DeliveryService{return &DeliveryService{store:database,now:time.Now}}

func (s *DeliveryService) CompleteMilestone(ctx context.Context,principal Principal,requestID,missionID,milestoneID string)(delivery.Milestone,error){if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return delivery.Milestone{},err};values,err:=s.store.Milestones(ctx,missionID);if err!=nil{return delivery.Milestone{},err};incidents,err:=s.store.OpenIncidents(ctx,missionID);if err!=nil{return delivery.Milestone{},err};if incident.BlocksDelivery(incidents){return delivery.Milestone{},platform.Wrap(platform.ErrConflict,"delivery.complete","mission",missionID,"unresolved incident blocks delivery",nil)};var current *delivery.Milestone;for index:=range values{if values[index].ID==milestoneID{current=&values[index];break}};if current==nil{return delivery.Milestone{},platform.Wrap(platform.ErrNotFound,"delivery.complete","milestone",milestoneID,"milestone not found",nil)};ready:=*current;if ready.Status!=delivery.Ready{ready,err=ready.MarkReady(values);if err!=nil{return delivery.Milestone{},err}};next,err:=ready.Complete(s.now());if err!=nil{return delivery.Milestone{},err};event,_:=audit.New(principal.UserID,requestID,"milestone.complete","milestone",milestoneID,"success",map[string]any{"mission_id":missionID},s.now());err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.UpdateMilestone(ctx,tx,next,current.Version);err!=nil{return err};return store.InsertAudit(ctx,tx,event)});return next,err}

func (s *DeliveryService) AcceptTelemetry(ctx context.Context,principal Principal,requestID string,value telemetry.Acceptance)(telemetry.Acceptance,error){if err:=auth.Authorize(principal.Role,auth.MissionController);err!=nil{return telemetry.Acceptance{},err};previous,err:=s.store.LastTelemetry(ctx,value.MissionID);if err!=nil{return telemetry.Acceptance{},err};if err:=telemetry.Contiguous(previous,value);err!=nil{return telemetry.Acceptance{},err};if value.ID==""{value.ID=store.NewID("tel")};accepted,err:=value.Decide(principal.UserID,true,"",s.now());if err!=nil{return telemetry.Acceptance{},err};event,_:=audit.New(principal.UserID,requestID,"telemetry.accept","mission",value.MissionID,"success",map[string]any{"sequence_end":value.SequenceEnd},s.now());err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.InsertTelemetry(ctx,tx,accepted);err!=nil{return err};return store.InsertAudit(ctx,tx,event)});return accepted,err}

func fmtConflict(message string)error{return platform.Wrap(platform.ErrConflict,"service.validate","reservation","",message,nil)}
