package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type CancellationResult struct {
	Mission mission.Mission `json:"mission"`
	ReservationsReleased int64 `json:"reservations_released"`
	JobsCancelled int64 `json:"jobs_cancelled"`
}

func (s *MissionService) Cancel(ctx context.Context,principal Principal,requestID,id,reason string)(CancellationResult,error){
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return CancellationResult{},err}
	if len(reason)<8{return CancellationResult{},platform.Wrap(platform.ErrInvalid,"mission.cancel","mission",id,"cancellation reason is too short",nil)}
	current,err:=s.store.Mission(ctx,id)
	if err!=nil{return CancellationResult{},err}
	openIncidents,err:=s.store.OpenIncidents(ctx,id)
	if err!=nil{return CancellationResult{},err}
	for _,value:=range openIncidents{if value.Severity==incident.Critical{return CancellationResult{},platform.Wrap(platform.ErrConflict,"mission.cancel","mission",id,"critical incident must be resolved first",nil)}}
	now:=s.now().UTC()
	next,err:=current.Transition(mission.Cancelled,now)
	if err!=nil{return CancellationResult{},err}
	result:=CancellationResult{Mission:next}
	event,_:=audit.New(principal.UserID,requestID,"mission.cancel","mission",id,"success",map[string]any{"reason":reason},now)
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		if err:=s.store.UpdateMissionStatus(ctx,tx,id,current.Status,next.Status,current.Version,now);err!=nil{return err}
		released,err:=releaseReservations(ctx,tx,id,now)
		if err!=nil{return err}
		result.ReservationsReleased=released
		cancelled,err:=s.store.CancelJobsForObject(ctx,tx,id,now)
		if err!=nil{return err}
		result.JobsCancelled=cancelled
		return store.InsertAudit(ctx,tx,event)
	})
	return result,err
}

func releaseReservations(ctx context.Context,tx *sql.Tx,missionID string,now time.Time)(int64,error){
	rows,err:=tx.QueryContext(ctx,`SELECT id,window_id,launch_resource_id FROM resource_reservations WHERE mission_id=? AND status='reserved'`,missionID)
	if err!=nil{return 0,platform.Wrap(platform.ErrUnavailable,"mission.release","mission",missionID,"list reservations",err)}
	type reservationTarget struct{id,window,launch string}
	var targets []reservationTarget
	for rows.Next(){var value reservationTarget;if err:=rows.Scan(&value.id,&value.window,&value.launch);err!=nil{rows.Close();return 0,err};targets=append(targets,value)}
	if err:=rows.Close();err!=nil{return 0,err}
	for _,value:=range targets{
		if _,err:=tx.ExecContext(ctx,`UPDATE integration_windows SET reserved=reserved-1,status='open',version=version+1 WHERE id=? AND reserved>0`,value.window);err!=nil{return 0,err}
		if _,err:=tx.ExecContext(ctx,`UPDATE launch_resources SET reserved=reserved-1,version=version+1 WHERE id=? AND reserved>0`,value.launch);err!=nil{return 0,err}
		if _,err:=tx.ExecContext(ctx,`UPDATE resource_reservations SET status='released',released_at=? WHERE id=? AND status='reserved'`,formatTimeForService(now),value.id);err!=nil{return 0,err}
	}
	return int64(len(targets)),nil
}
