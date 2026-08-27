package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/compliance"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/payload"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type OperationsService struct {
	store *store.Store
	now func() time.Time
}

func NewOperationsService(database *store.Store) *OperationsService {
	return &OperationsService{store:database, now:time.Now}
}

func (s *OperationsService) DecideCompliance(ctx context.Context, principal Principal, requestID, missionID string, approved bool, reason string, validity time.Duration) (compliance.Case,error) {
	if err:=auth.Authorize(principal.Role,auth.ComplianceReviewer);err!=nil{return compliance.Case{},err}
	current,err:=s.store.ComplianceByMission(ctx,missionID)
	if err!=nil{return compliance.Case{},err}
	now:=s.now().UTC()
	if current.Status==compliance.Pending {
		current,err=current.BeginReview(principal.UserID,now)
		if err!=nil{return compliance.Case{},err}
	}
	next,err:=current.Decide(approved,reason,validity,now)
	if err!=nil{return compliance.Case{},err}
	event,_:=audit.New(principal.UserID,requestID,"compliance.decide","case",next.ID,"success",map[string]any{"approved":approved,"mission_id":missionID},now)
	job,_:=jobs.New("clearance_notification",missionID,map[string]any{"case_id":next.ID,"status":next.Status},5,now)
	job.ID=store.NewID("job")
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		result,execErr:=tx.ExecContext(ctx,`UPDATE compliance_cases SET status=?,reviewer_id=?,decision_reason=?,expires_at=?,version=?,updated_at=? WHERE id=? AND version=?`,next.Status,next.ReviewerID,next.DecisionReason,nullableTimeForService(next.ExpiresAt),next.Version,formatTimeForService(next.UpdatedAt),next.ID,current.Version-1)
		if execErr!=nil{return platform.Wrap(platform.ErrUnavailable,"operations.decide","case",next.ID,"update compliance case",execErr)}
		count,_:=result.RowsAffected()
		if count==0{return platform.Wrap(platform.ErrVersion,"operations.decide","case",next.ID,"case changed concurrently",nil)}
		if err:=s.store.InsertJob(ctx,tx,job);err!=nil{return err}
		return store.InsertAudit(ctx,tx,event)
	})
	return next,err
}

func (s *OperationsService) AddPayloadRevision(ctx context.Context, principal Principal, requestID, missionID, digest string, mass, power int64) (payload.Revision,error) {
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return payload.Revision{},err}
	currentMission,err:=s.store.Mission(ctx,missionID)
	if err!=nil{return payload.Revision{},err}
	if currentMission.Status==mission.Delivered||currentMission.Status==mission.Cancelled{return payload.Revision{},platform.Wrap(platform.ErrInvalidState,"operations.payload","mission",missionID,"mission is closed",nil)}
	var revisions []payload.Revision
	rows,err:=s.store.DB().QueryContext(ctx,`SELECT id,mission_id,revision_number,status,manifest_digest,mass_grams,power_milliwatts,version,created_at,updated_at FROM payload_revisions WHERE mission_id=? ORDER BY revision_number`,missionID)
	if err!=nil{return payload.Revision{},platform.Wrap(platform.ErrUnavailable,"operations.payload","mission",missionID,"list revisions",err)}
	for rows.Next(){var value payload.Revision;var created,updated string;if scanErr:=rows.Scan(&value.ID,&value.MissionID,&value.Number,&value.Status,&value.ManifestDigest,&value.MassGrams,&value.PowerMilliwatts,&value.Version,&created,&updated);scanErr!=nil{rows.Close();return payload.Revision{},scanErr};value.CreatedAt,_=time.Parse(time.RFC3339Nano,created);value.UpdatedAt,_=time.Parse(time.RFC3339Nano,updated);revisions=append(revisions,value)}
	rows.Close()
	now:=s.now().UTC()
	value,err:=payload.NewRevision(missionID,payload.NextNumber(revisions),digest,mass,power,now)
	if err!=nil{return payload.Revision{},err}
	value.ID=store.NewID("pay")
	event,_:=audit.New(principal.UserID,requestID,"payload.revision.create","mission",missionID,"success",map[string]any{"revision_id":value.ID,"number":value.Number},now)
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		for _,old:=range revisions{
			if old.Status==payload.Approved{
				if _,execErr:=tx.ExecContext(ctx,`UPDATE payload_revisions SET status='superseded',version=version+1,updated_at=? WHERE id=? AND status='approved'`,formatTimeForService(now),old.ID);execErr!=nil{return execErr}
			}
		}
		if err:=store.InsertPayload(ctx,tx,value);err!=nil{return err}
		if _,execErr:=tx.ExecContext(ctx,`UPDATE missions SET current_payload_revision_id=?,version=version+1,updated_at=? WHERE id=?`,value.ID,formatTimeForService(now),missionID);execErr!=nil{return execErr}
		return store.InsertAudit(ctx,tx,event)
	})
	return value,err
}

func (s *OperationsService) OpenIncident(ctx context.Context, principal Principal, requestID, missionID string, severity incident.Severity, summary string) (incident.Incident,error) {
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return incident.Incident{},err}
	now:=s.now().UTC()
	value,err:=incident.New(missionID,severity,summary,now)
	if err!=nil{return incident.Incident{},err}
	value.ID=store.NewID("inc")
	event,_:=audit.New(principal.UserID,requestID,"incident.open","incident",value.ID,"success",map[string]any{"mission_id":missionID,"severity":severity},now)
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.InsertIncident(ctx,tx,value);err!=nil{return err};return store.InsertAudit(ctx,tx,event)})
	return value,err
}

func nullableTimeForService(value *time.Time) any { if value==nil{return nil};return formatTimeForService(*value) }
func formatTimeForService(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }
