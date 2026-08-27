package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/compliance"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

func serviceStore(t *testing.T)*store.Store{t.Helper();value,err:=store.Open(context.Background(),filepath.Join(t.TempDir(),"service.db"));if err!=nil{t.Fatal(err)};t.Cleanup(func(){value.Close()});if err:=value.SeedCatalog(context.Background(),time.Now());err!=nil{t.Fatal(err)};return value}

func TestSessionLoginAuthenticationAndLogout(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();sessions:=NewSessionService(database,time.Hour,"test-salt")
	if err:=sessions.Bootstrap(ctx,"operator","long-test-password");err!=nil{t.Fatalf("bootstrap: %v",err)}
	if err:=sessions.Bootstrap(ctx,"operator","long-test-password");err!=nil{t.Fatalf("idempotent bootstrap: %v",err)}
	if _,_,err:=sessions.Login(ctx,"operator","wrong");!errors.Is(err,platform.ErrUnauthorized){t.Fatalf("wrong password=%v",err)}
	token,session,err:=sessions.Login(ctx,"operator","long-test-password");if err!=nil{t.Fatalf("login: %v",err)}
	if token==""||session.ID==""{t.Fatalf("token=%q session=%+v",token,session)}
	principal,err:=sessions.Authenticate(ctx,token);if err!=nil{t.Fatalf("authenticate: %v",err)}
	if principal.UserID!=session.UserID||principal.SessionID!=session.ID||principal.Role!=auth.Operator{t.Fatalf("principal=%+v",principal)}
	if _,err:=sessions.Authenticate(ctx,"wrong-token");!errors.Is(err,platform.ErrUnauthorized){t.Fatalf("wrong token=%v",err)}
	if err:=sessions.Logout(ctx,principal);err!=nil{t.Fatalf("logout: %v",err)}
	if _,err:=sessions.Authenticate(ctx,token);!errors.Is(err,platform.ErrUnauthorized){t.Fatalf("revoked token=%v",err)}
}

func TestSessionExpiration(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();sessions:=NewSessionService(database,time.Minute,"test-salt");now:=time.Now().UTC();sessions.now=func()time.Time{return now}
	if err:=sessions.Bootstrap(ctx,"operator","long-test-password");err!=nil{t.Fatal(err)}
	token,_,err:=sessions.Login(ctx,"operator","long-test-password");if err!=nil{t.Fatal(err)}
	sessions.now=func()time.Time{return now.Add(time.Minute)}
	if _,err:=sessions.Authenticate(ctx,token);!errors.Is(err,platform.ErrExpired){t.Fatalf("expiry=%v",err)}
}

func TestMissionCreateAndActivateAtomically(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();missions:=NewMissionService(database);fixed:=time.Date(2026,8,27,12,0,0,0,time.UTC);missions.now=func()time.Time{return fixed};principal:=Principal{UserID:"operator",Role:auth.Operator}
	created,err:=missions.Create(ctx,principal,"request-1",mission.CreateCommand{CustomerID:"cus_demo_id",Name:"SEA export mission",DestinationCountry:"SG"});if err!=nil{t.Fatalf("create: %v",err)}
	if created.Status!=mission.Draft||created.Version!=1{t.Fatalf("created=%+v",created)}
	activated,clearance,err:=missions.Activate(ctx,principal,"request-2",created.ID);if err!=nil{t.Fatalf("activate: %v",err)}
	if activated.Status!=mission.UnderReview||clearance.MissionID!=created.ID{t.Fatalf("activated=%+v clearance=%+v",activated,clearance)}
	stored,err:=database.Mission(ctx,created.ID);if err!=nil||stored.Status!=mission.UnderReview{t.Fatalf("stored=%+v err=%v",stored,err)}
	storedClearance,err:=database.ComplianceByMission(ctx,created.ID);if err!=nil||storedClearance.ID!=clearance.ID{t.Fatalf("clearance=%+v err=%v",storedClearance,err)}
	events,err:=database.AuditEvents(ctx,audit.Filter{ObjectID:created.ID,Limit:10});if err!=nil{t.Fatal(err)};if len(events)!=2{t.Fatalf("events=%d",len(events))}
}

func TestMissionActivateLeavesNoHalfStateOnAuditFailure(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();missions:=NewMissionService(database);fixed:=time.Date(2026,8,27,12,0,0,0,time.UTC);missions.now=func()time.Time{return fixed};principal:=Principal{UserID:"operator",Role:auth.Operator}
	created,err:=missions.Create(ctx,principal,"request-1",mission.CreateCommand{CustomerID:"cus_demo_id",Name:"SEA export mission",DestinationCountry:"SG"});if err!=nil{t.Fatalf("create: %v",err)}
	// Force the compliance/audit transaction to fail by pre-inserting a compliance
	// case for the mission, violating the mission_id UNIQUE constraint.
	if _,err:=database.DB().ExecContext(ctx,`INSERT INTO compliance_cases(id,mission_id,destination_country,status,version,updated_at) VALUES(?,?,?,?,?,?)`,store.NewID("cmp"),created.ID,"SG",compliance.Pending,1,missions.now().Format(time.RFC3339Nano));err!=nil{t.Fatalf("seed conflicting case: %v",err)}
	if _,_,err:=missions.Activate(ctx,principal,"request-2",created.ID);err==nil{t.Fatalf("expected activation to fail when compliance insert conflicts")}
	// Mission must remain in Draft (not UnderReview) so it can be reactivated.
	stored,err:=database.Mission(ctx,created.ID);if err!=nil{t.Fatalf("mission: %v",err)}
	if stored.Status!=mission.Draft{t.Fatalf("mission left in %s half-state, want %s",stored.Status,mission.Draft)}
	// No mission.activate audit event should have been recorded for the failed attempt.
	events,err:=database.AuditEvents(ctx,audit.Filter{ObjectID:created.ID,Action:"mission.activate",Limit:10});if err!=nil{t.Fatal(err)}
	if len(events)!=0{t.Fatalf("recorded %d activate events on failure, want 0",len(events))}
	// After removing the conflicting case, reactivation should succeed and produce
	// both a compliance case and an audit record.
	if _,err:=database.DB().ExecContext(ctx,`DELETE FROM compliance_cases WHERE mission_id=?`,created.ID);err!=nil{t.Fatalf("clear conflicting case: %v",err)}
	_,clearance,err:=missions.Activate(ctx,principal,"request-3",created.ID);if err!=nil{t.Fatalf("reactivate: %v",err)}
	if stored,err:=database.Mission(ctx,created.ID);err!=nil||stored.Status!=mission.UnderReview{t.Fatalf("reactivated stored=%+v err=%v",stored,err)}
	if _,err:=database.ComplianceByMission(ctx,created.ID);err!=nil{t.Fatalf("reactivated clearance: %v",err)}
	_=clearance
}

func TestMissionCreateEnforcesRoleAndInput(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();missions:=NewMissionService(database)
	command:=mission.CreateCommand{CustomerID:"cus_demo_id",Name:"SEA export mission",DestinationCountry:"SG"}
	if _,err:=missions.Create(ctx,Principal{Role:auth.ComplianceReviewer},"request",command);!errors.Is(err,platform.ErrForbidden){t.Fatalf("reviewer create=%v",err)}
	if _,err:=missions.Create(ctx,Principal{Role:auth.Operator},"request",mission.CreateCommand{});!errors.Is(err,platform.ErrInvalid){t.Fatalf("invalid create=%v",err)}
	if _,err:=missions.Create(ctx,Principal{Role:auth.Operator},"request",mission.CreateCommand{CustomerID:"missing",Name:"SEA export mission",DestinationCountry:"SG"});!errors.Is(err,platform.ErrConflict){t.Fatalf("missing customer=%v",err)}
}

func TestOpenIncidentBatchPartialFailure(t *testing.T){
	database:=serviceStore(t);ctx:=context.Background();missions:=NewMissionService(database);operations:=NewOperationsService(database);principal:=Principal{UserID:"operator",Role:auth.Operator}
	created,err:=missions.Create(ctx,principal,"request",mission.CreateCommand{CustomerID:"cus_demo_id",Name:"SEA export mission",DestinationCountry:"SG"});if err!=nil{t.Fatal(err)}
	items:=[]IncidentItem{{MissionID:created.ID,Severity:incident.High,Summary:"payload thermal excursion"},{MissionID:"missing",Severity:incident.Low,Summary:"missing mission report"},{MissionID:created.ID,Severity:"invalid",Summary:"invalid severity report"}}
	results,err:=operations.OpenIncidentBatch(ctx,principal,"request",items);if err!=nil{t.Fatalf("batch: %v",err)}
	if len(results)!=3||BatchSucceeded(results)!=1||BatchFailed(results)!=2{t.Fatalf("results=%+v",results)}
	if results[0].Incident==nil||results[1].ErrorCode==""||results[2].ErrorCode==""{t.Fatalf("partial results=%+v",results)}
}
