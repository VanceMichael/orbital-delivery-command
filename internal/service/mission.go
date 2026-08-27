package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/compliance"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type MissionService struct{store *store.Store;now func()time.Time}
func NewMissionService(database *store.Store)*MissionService{return &MissionService{store:database,now:time.Now}}

func (s *MissionService) Create(ctx context.Context,principal Principal,requestID string,command mission.CreateCommand)(mission.Mission,error){if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return mission.Mission{},err};if err:=command.Validate();err!=nil{return mission.Mission{},err};now:=s.now().UTC();value:=mission.Mission{ID:store.NewID("mis"),CustomerID:command.CustomerID,Name:command.Name,DestinationCountry:command.DestinationCountry,Status:mission.Draft,Version:1,CreatedAt:now,UpdatedAt:now};event,_:=audit.New(principal.UserID,requestID,"mission.create","mission",value.ID,"success",map[string]any{"destination":value.DestinationCountry},now);err:=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.InsertMission(ctx,tx,value);err!=nil{return err};if err:=s.store.InsertMilestonePlan(ctx,tx,value.ID,now);err!=nil{return err};return store.InsertAudit(ctx,tx,event)});return value,err}

func (s *MissionService) Activate(ctx context.Context,principal Principal,requestID,id string)(mission.Mission,compliance.Case,error){
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return mission.Mission{},compliance.Case{},err}
	current,err:=s.store.Mission(ctx,id)
	if err!=nil{return mission.Mission{},compliance.Case{},err}
	now:=s.now().UTC()
	review,err:=current.Transition(mission.UnderReview,now)
	if err!=nil{return mission.Mission{},compliance.Case{},err}
	caseValue:=compliance.Case{ID:store.NewID("cmp"),MissionID:id,DestinationCountry:current.DestinationCountry,Status:compliance.Pending,Version:1,UpdatedAt:now}
	event,_:=audit.New(principal.UserID,requestID,"mission.activate","mission",id,"success",map[string]any{"compliance_case_id":caseValue.ID},now)
	if err:=s.store.CommitMissionActivation(ctx,id,current.Status,review.Status,current.Version,now);err!=nil{
		return review,caseValue,err
	}
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		if err:=store.InsertCompliance(ctx,tx,caseValue);err!=nil{return err}
		return store.InsertAudit(ctx,tx,event)
	})
	return review,caseValue,err
}

func (s *MissionService) MarkReady(ctx context.Context,principal Principal,requestID,id string,payloadApproved,windowReserved,launchReserved bool)(mission.Mission,error){if err:=auth.Authorize(principal.Role,auth.MissionController);err!=nil{return mission.Mission{},err};current,err:=s.store.Mission(ctx,id);if err!=nil{return mission.Mission{},err};clearance,err:=s.store.ComplianceByMission(ctx,id);if err!=nil{return mission.Mission{},err};now:=s.now().UTC();if err:=clearance.Effective(now);err!=nil{return mission.Mission{},err};if err:=current.ValidateLaunchReadiness(true,payloadApproved,windowReserved,launchReserved);err!=nil{return mission.Mission{},err};next,err:=current.Transition(mission.ReadyToLaunch,now);if err!=nil{return mission.Mission{},err};event,_:=audit.New(principal.UserID,requestID,"mission.ready","mission",id,"success",map[string]any{"version":next.Version},now);err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=s.store.UpdateMissionStatus(ctx,tx,id,current.Status,next.Status,current.Version,now);err!=nil{return err};return store.InsertAudit(ctx,tx,event)});return next,err}
