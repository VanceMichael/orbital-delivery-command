package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/compliance"
	"github.com/VanceMichael/orbital-delivery-command/internal/delivery"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/payload"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/resource"
	"github.com/VanceMichael/orbital-delivery-command/internal/telemetry"
)

func InsertAudit(ctx context.Context,q Querier,event audit.Event) error {
	if event.ID==""{event.ID=NewID("aud")}
	_,err:=q.ExecContext(ctx,`INSERT INTO audit_events(id,actor_id,request_id,action,object_type,object_id,result,details,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,event.ID,event.ActorID,event.RequestID,event.Action,event.ObjectType,event.ObjectID,event.Result,[]byte(event.Details),formatTime(event.CreatedAt))
	if err!=nil{return mapError("store.insert_audit","audit",event.ID,err)}
	return nil
}

func InsertMission(ctx context.Context,q Querier,value mission.Mission) error {
	_,err:=q.ExecContext(ctx,`INSERT INTO missions(id,customer_id,name,destination_country,status,current_payload_revision_id,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,value.ID,value.CustomerID,value.Name,value.DestinationCountry,value.Status,nil,value.Version,formatTime(value.CreatedAt),formatTime(value.UpdatedAt))
	if err!=nil{return mapError("store.insert_mission","mission",value.ID,err)}
	return nil
}

func InsertCompliance(ctx context.Context,q Querier,value compliance.Case) error {
	_,err:=q.ExecContext(ctx,`INSERT INTO compliance_cases(id,mission_id,destination_country,status,reviewer_id,decision_reason,expires_at,version,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.DestinationCountry,value.Status,nil,value.DecisionReason,nullableTime(value.ExpiresAt),value.Version,formatTime(value.UpdatedAt))
	if err!=nil{return mapError("store.insert_compliance","case",value.ID,err)}
	return nil
}

func (s *Store) Mission(ctx context.Context,id string)(mission.Mission,error){return scanMission(s.db.QueryRowContext(ctx,`SELECT id,customer_id,name,destination_country,status,COALESCE(current_payload_revision_id,''),version,created_at,updated_at FROM missions WHERE id=?`,id),id)}
func scanMission(row *sql.Row,id string)(mission.Mission,error){var value mission.Mission;var created,updated string;err:=row.Scan(&value.ID,&value.CustomerID,&value.Name,&value.DestinationCountry,&value.Status,&value.CurrentPayloadRevisionID,&value.Version,&created,&updated);if err!=nil{return mission.Mission{},mapError("store.mission","mission",id,err)};value.CreatedAt,err=parseTime(created);if err!=nil{return mission.Mission{},err};value.UpdatedAt,err=parseTime(updated);return value,err}

func (s *Store) ComplianceByMission(ctx context.Context,missionID string)(compliance.Case,error){var value compliance.Case;var reviewer sql.NullString;var expires sql.NullString;var updated string;err:=s.db.QueryRowContext(ctx,`SELECT id,mission_id,destination_country,status,reviewer_id,decision_reason,expires_at,version,updated_at FROM compliance_cases WHERE mission_id=?`,missionID).Scan(&value.ID,&value.MissionID,&value.DestinationCountry,&value.Status,&reviewer,&value.DecisionReason,&expires,&value.Version,&updated);if err!=nil{return compliance.Case{},mapError("store.compliance","case",missionID,err)};value.ReviewerID=reviewer.String;value.ExpiresAt,err=parseNullable(expires);if err!=nil{return compliance.Case{},err};value.UpdatedAt,err=parseTime(updated);return value,err}

func (s *Store) UpdateMissionStatus(ctx context.Context,q Querier,id string,from,to mission.Status,version int64,now time.Time) error {result,err:=q.ExecContext(ctx,`UPDATE missions SET status=?,version=version+1,updated_at=? WHERE id=? AND status=? AND version=?`,to,formatTime(now),id,from,version);if err!=nil{return mapError("store.update_mission","mission",id,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrVersion,"store.update_mission","mission",id,"mission changed concurrently",nil)};return nil}

func InsertPayload(ctx context.Context,q Querier,value payload.Revision)error{_,err:=q.ExecContext(ctx,`INSERT INTO payload_revisions(id,mission_id,revision_number,status,manifest_digest,mass_grams,power_milliwatts,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.Number,value.Status,value.ManifestDigest,value.MassGrams,value.PowerMilliwatts,value.Version,formatTime(value.CreatedAt),formatTime(value.UpdatedAt));if err!=nil{return mapError("store.insert_payload","revision",value.ID,err)};return nil}

func (s *Store) Payload(ctx context.Context,id string)(payload.Revision,error){var value payload.Revision;var created,updated string;err:=s.db.QueryRowContext(ctx,`SELECT id,mission_id,revision_number,status,manifest_digest,mass_grams,power_milliwatts,version,created_at,updated_at FROM payload_revisions WHERE id=?`,id).Scan(&value.ID,&value.MissionID,&value.Number,&value.Status,&value.ManifestDigest,&value.MassGrams,&value.PowerMilliwatts,&value.Version,&created,&updated);if err!=nil{return payload.Revision{},mapError("store.payload","revision",id,err)};value.CreatedAt,_=parseTime(created);value.UpdatedAt,_=parseTime(updated);return value,nil}

func (s *Store) Window(ctx context.Context,id string)(resource.IntegrationWindow,error){var value resource.IntegrationWindow;var starts,ends string;err:=s.db.QueryRowContext(ctx,`SELECT id,site,bay,starts_at,ends_at,capacity,reserved,status,version FROM integration_windows WHERE id=?`,id).Scan(&value.ID,&value.Site,&value.Bay,&starts,&ends,&value.Capacity,&value.Reserved,&value.Status,&value.Version);if err!=nil{return resource.IntegrationWindow{},mapError("store.window","window",id,err)};value.StartsAt,_=parseTime(starts);value.EndsAt,_=parseTime(ends);return value,nil}

func (s *Store) LaunchResource(ctx context.Context,id string)(resource.LaunchResource,error){var value resource.LaunchResource;var launch string;err:=s.db.QueryRowContext(ctx,`SELECT id,provider,vehicle,launch_at,max_mass_grams,max_power_milliwatts,capacity,reserved,version FROM launch_resources WHERE id=?`,id).Scan(&value.ID,&value.Provider,&value.Vehicle,&launch,&value.MaxMassGrams,&value.MaxPowerMilliwatts,&value.Capacity,&value.Reserved,&value.Version);if err!=nil{return resource.LaunchResource{},mapError("store.launch_resource","launch_resource",id,err)};value.LaunchAt,_=parseTime(launch);return value,nil}

func (s *Store) ClaimReservationWindow(
	ctx context.Context,
	claim IdempotencyRecord,
	window resource.IntegrationWindow,
) error {
	return s.Transact(ctx, func(tx *sql.Tx) error {
		if err := s.ClaimIdempotency(ctx, tx, claim); err != nil {
			return err
		}
		return ReserveWindow(ctx, tx, window.ID, window.Version)
	})
}

func ReserveWindow(ctx context.Context,q Querier,id string,version int64)error{result,err:=q.ExecContext(ctx,`UPDATE integration_windows SET reserved=reserved+1,status=CASE WHEN reserved+1=capacity THEN 'reserved' ELSE status END,version=version+1 WHERE id=? AND version=? AND status<>'closed' AND reserved<capacity`,id,version);if err!=nil{return mapError("store.reserve_window","window",id,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrCapacity,"store.reserve_window","window",id,"capacity or version conflict",nil)};return nil}
func ReserveLaunch(ctx context.Context,q Querier,id string,version,mass,power int64)error{result,err:=q.ExecContext(ctx,`UPDATE launch_resources SET reserved=reserved+1,version=version+1 WHERE id=? AND version=? AND reserved<capacity AND max_mass_grams>=? AND max_power_milliwatts>=?`,id,version,mass,power);if err!=nil{return mapError("store.reserve_launch","launch_resource",id,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrCapacity,"store.reserve_launch","launch_resource",id,"capacity, envelope or version conflict",nil)};return nil}
func InsertReservation(ctx context.Context,q Querier,value resource.Reservation)error{_,err:=q.ExecContext(ctx,`INSERT INTO resource_reservations(id,mission_id,payload_revision_id,window_id,launch_resource_id,status,created_at,released_at) VALUES(?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.PayloadRevisionID,value.WindowID,value.LaunchResourceID,value.Status,formatTime(value.CreatedAt),nullableTime(value.ReleasedAt));if err!=nil{return mapError("store.insert_reservation","reservation",value.ID,err)};return nil}

func (s *Store) Milestones(ctx context.Context,missionID string)([]delivery.Milestone,error){rows,err:=s.db.QueryContext(ctx,`SELECT id,mission_id,code,position,status,due_at,completed_at,version FROM delivery_milestones WHERE mission_id=? ORDER BY position,id`,missionID);if err!=nil{return nil,mapError("store.milestones","mission",missionID,err)};defer rows.Close();var values []delivery.Milestone;for rows.Next(){var value delivery.Milestone;var due string;var completed sql.NullString;if err:=rows.Scan(&value.ID,&value.MissionID,&value.Code,&value.Position,&value.Status,&due,&completed,&value.Version);err!=nil{return nil,mapError("store.milestones","mission",missionID,err)};value.DueAt,_=parseTime(due);value.CompletedAt,_=parseNullable(completed);values=append(values,value)};return values,rows.Err()}
func UpdateMilestone(ctx context.Context,q Querier,value delivery.Milestone,expected int64)error{result,err:=q.ExecContext(ctx,`UPDATE delivery_milestones SET status=?,completed_at=?,version=? WHERE id=? AND version=?`,value.Status,nullableTime(value.CompletedAt),value.Version,value.ID,expected);if err!=nil{return mapError("store.update_milestone","milestone",value.ID,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrVersion,"store.update_milestone","milestone",value.ID,"milestone changed concurrently",nil)};return nil}

func (s *Store) OpenIncidents(ctx context.Context,missionID string)([]incident.Incident,error){rows,err:=s.db.QueryContext(ctx,`SELECT id,mission_id,severity,status,summary,owner_id,resolution,opened_at,updated_at,version FROM incidents WHERE mission_id=? AND status<>'resolved'`,missionID);if err!=nil{return nil,mapError("store.incidents","mission",missionID,err)};defer rows.Close();values:=[]incident.Incident{};for rows.Next(){var value incident.Incident;var opened,updated string;if err:=rows.Scan(&value.ID,&value.MissionID,&value.Severity,&value.Status,&value.Summary,&value.OwnerID,&value.Resolution,&opened,&updated,&value.Version);err!=nil{return nil,err};value.OpenedAt,_=parseTime(opened);value.UpdatedAt,_=parseTime(updated);values=append(values,value)};return values,rows.Err()}
func InsertIncident(ctx context.Context,q Querier,value incident.Incident)error{_,err:=q.ExecContext(ctx,`INSERT INTO incidents(id,mission_id,severity,status,summary,owner_id,resolution,opened_at,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.Severity,value.Status,value.Summary,value.OwnerID,value.Resolution,formatTime(value.OpenedAt),formatTime(value.UpdatedAt),value.Version);if err!=nil{return mapError("store.insert_incident","incident",value.ID,err)};return nil}

func InsertTelemetry(ctx context.Context,q Querier,value telemetry.Acceptance)error{_,err:=q.ExecContext(ctx,`INSERT INTO telemetry_acceptances(id,mission_id,sequence_start,sequence_end,packet_count,payload_digest,status,accepted_by,accepted_at,reason,version) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.SequenceStart,value.SequenceEnd,value.PacketCount,value.PayloadDigest,value.Status,value.AcceptedBy,nullableTime(value.AcceptedAt),value.Reason,value.Version);if err!=nil{return mapError("store.insert_telemetry","acceptance",value.ID,err)};return nil}
func (s *Store) LastTelemetry(ctx context.Context,missionID string)(*telemetry.Acceptance,error){var value telemetry.Acceptance;var accepted sql.NullString;err:=s.db.QueryRowContext(ctx,`SELECT id,mission_id,sequence_start,sequence_end,packet_count,payload_digest,status,accepted_by,accepted_at,reason,version FROM telemetry_acceptances WHERE mission_id=? ORDER BY sequence_end DESC LIMIT 1`,missionID).Scan(&value.ID,&value.MissionID,&value.SequenceStart,&value.SequenceEnd,&value.PacketCount,&value.PayloadDigest,&value.Status,&value.AcceptedBy,&accepted,&value.Reason,&value.Version);if errors.Is(err,sql.ErrNoRows){return nil,nil};if err!=nil{return nil,mapError("store.last_telemetry","mission",missionID,err)};value.AcceptedAt,_=parseNullable(accepted);return &value,nil}
