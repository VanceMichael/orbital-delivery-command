package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/compliance"
	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/resource"
)

func openTestStore(t *testing.T)*Store{t.Helper();value,err:=Open(context.Background(),filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatalf("open store: %v",err)};t.Cleanup(func(){_ = value.Close()});return value}
func seedCustomer(t *testing.T,s *Store,id string){t.Helper();_,err:=s.DB().Exec(`INSERT INTO customers(id,legal_name,country_code,external_ref,active,created_at) VALUES(?,?,?,?,?,?)`,id,"Customer","SG","ref-"+id,true,formatTime(time.Now()));if err!=nil{t.Fatalf("seed customer: %v",err)}}
func sampleMission(id,customer string,now time.Time)mission.Mission{return mission.Mission{ID:id,CustomerID:customer,Name:"Export mission",DestinationCountry:"SG",Status:mission.Draft,Version:1,CreatedAt:now,UpdatedAt:now}}

func TestOpenAppliesSchemaAndForeignKeys(t *testing.T){
	s:=openTestStore(t)
	ctx:=context.Background()
	var version int
	if err:=s.DB().QueryRowContext(ctx,`SELECT version FROM schema_migrations`).Scan(&version);err!=nil{t.Fatalf("migration row: %v",err)}
	if version!=1{t.Fatalf("version=%d",version)}
	err:=InsertMission(ctx,s.DB(),sampleMission("mis","missing",time.Now()))
	if !errors.Is(err,platform.ErrConflict){t.Fatalf("expected foreign key conflict, got %v",err)}
	var enabled int
	if err:=s.DB().QueryRow(`PRAGMA foreign_keys`).Scan(&enabled);err!=nil||enabled!=1{t.Fatalf("foreign_keys=%d err=%v",enabled,err)}
}

func TestTransactionCommitAndRollback(t *testing.T){
	s:=openTestStore(t);seedCustomer(t,s,"cus")
	ctx:=context.Background();now:=time.Now()
	committed:=sampleMission("committed","cus",now)
	if err:=s.Transact(ctx,func(tx *sql.Tx)error{return InsertMission(ctx,tx,committed)});err!=nil{t.Fatalf("commit: %v",err)}
	if _,err:=s.Mission(ctx,"committed");err!=nil{t.Fatalf("committed mission missing: %v",err)}
	rollback:=errors.New("force rollback")
	err:=s.Transact(ctx,func(tx *sql.Tx)error{if err:=InsertMission(ctx,tx,sampleMission("rolled-back","cus",now));err!=nil{return err};return rollback})
	if !errors.Is(err,rollback){t.Fatalf("rollback error=%v",err)}
	if _,err:=s.Mission(ctx,"rolled-back");!errors.Is(err,platform.ErrNotFound){t.Fatalf("rolled back row exists: %v",err)}
}

func TestMissionAndComplianceRoundTrip(t *testing.T){
	s:=openTestStore(t);seedCustomer(t,s,"cus")
	ctx:=context.Background();now:=time.Now().UTC();value:=sampleMission("mis","cus",now)
	caseValue:=compliance.Case{ID:"cmp",MissionID:"mis",DestinationCountry:"SG",Status:compliance.Pending,Version:1,UpdatedAt:now}
	if err:=s.Transact(ctx,func(tx *sql.Tx)error{if err:=InsertMission(ctx,tx,value);err!=nil{return err};return InsertCompliance(ctx,tx,caseValue)});err!=nil{t.Fatalf("insert: %v",err)}
	loaded,err:=s.Mission(ctx,"mis");if err!=nil{t.Fatalf("mission: %v",err)}
	if loaded.CustomerID!="cus"||loaded.Status!=mission.Draft||loaded.Version!=1{t.Fatalf("loaded=%+v",loaded)}
	clearance,err:=s.ComplianceByMission(ctx,"mis");if err!=nil{t.Fatalf("compliance: %v",err)}
	if clearance.ID!="cmp"||clearance.Status!=compliance.Pending{t.Fatalf("clearance=%+v",clearance)}
}

func TestOptimisticMissionUpdate(t *testing.T){
	s:=openTestStore(t);seedCustomer(t,s,"cus");ctx:=context.Background();now:=time.Now()
	if err:=InsertMission(ctx,s.DB(),sampleMission("mis","cus",now));err!=nil{t.Fatal(err)}
	if err:=s.UpdateMissionStatus(ctx,s.DB(),"mis",mission.Draft,mission.UnderReview,1,now);err!=nil{t.Fatalf("first update: %v",err)}
	if err:=s.UpdateMissionStatus(ctx,s.DB(),"mis",mission.Draft,mission.Cancelled,1,now);!errors.Is(err,platform.ErrVersion){t.Fatalf("expected version conflict, got %v",err)}
	loaded,_:=s.Mission(ctx,"mis")
	if loaded.Status!=mission.UnderReview||loaded.Version!=2{t.Fatalf("loaded=%+v",loaded)}
}

func TestConditionalCapacityUnderConcurrency(t *testing.T){
	s:=openTestStore(t);ctx:=context.Background();now:=time.Now();window:=resource.IntegrationWindow{ID:"win",Site:"site",Bay:"A",StartsAt:now,EndsAt:now.Add(time.Hour),Capacity:1,Status:resource.WindowOpen,Version:1}
	_,err:=s.DB().Exec(`INSERT INTO integration_windows(id,site,bay,starts_at,ends_at,capacity,reserved,status,version) VALUES(?,?,?,?,?,?,?,?,?)`,window.ID,window.Site,window.Bay,formatTime(window.StartsAt),formatTime(window.EndsAt),window.Capacity,0,window.Status,window.Version);if err!=nil{t.Fatal(err)}
	start:=make(chan struct{});results:=make(chan error,2);var wg sync.WaitGroup
	for range 2{wg.Add(1);go func(){defer wg.Done();<-start;results<-ReserveWindow(ctx,s.DB(),"win",1)}()}
	close(start);wg.Wait();close(results)
	success,failed:=0,0
	for err:=range results{if err==nil{success++}else if errors.Is(err,platform.ErrCapacity){failed++}else{t.Fatalf("unexpected error: %v",err)}}
	if success!=1||failed!=1{t.Fatalf("success=%d failed=%d",success,failed)}
	loaded,_:=s.Window(ctx,"win");if loaded.Reserved!=1||loaded.Status!=resource.WindowReserved{t.Fatalf("window=%+v",loaded)}
}

func TestSessionPersistenceAndRevocation(t *testing.T){
	s:=openTestStore(t);ctx:=context.Background();now:=time.Now();user:=auth.User{ID:"usr",Username:"operator",PasswordHash:"hash",Role:auth.Operator,Active:true}
	if err:=s.CreateUser(ctx,user);err!=nil{t.Fatal(err)}
	loaded,err:=s.UserByUsername(ctx,"operator");if err!=nil||loaded.ID!="usr"{t.Fatalf("user=%+v err=%v",loaded,err)}
	session:=auth.Session{ID:"ses",UserID:"usr",TokenHash:"digest",Role:auth.Operator,ExpiresAt:now.Add(time.Hour),CreatedAt:now}
	if err:=s.SaveSession(ctx,session);err!=nil{t.Fatal(err)}
	loadedSession,err:=s.SessionByTokenHash(ctx,"digest");if err!=nil||loadedSession.ID!="ses"{t.Fatalf("session=%+v err=%v",loadedSession,err)}
	if err:=s.RevokeSession(ctx,"ses",now);err!=nil{t.Fatal(err)}
	revoked,err:=s.SessionByTokenHash(ctx,"digest");if err!=nil||revoked.RevokedAt==nil{t.Fatalf("revoked=%+v err=%v",revoked,err)}
	if err:=s.RevokeSession(ctx,"ses",now);!errors.Is(err,platform.ErrNotFound){t.Fatalf("double revoke=%v",err)}
}

func TestRestartRecovery(t *testing.T){
	path:=filepath.Join(t.TempDir(),"restart.db");ctx:=context.Background();first,err:=Open(ctx,path);if err!=nil{t.Fatal(err)}
	seedCustomer(t,first,"cus");now:=time.Now();if err:=InsertMission(ctx,first.DB(),sampleMission("mis","cus",now));err!=nil{t.Fatal(err)};if err:=first.Close();err!=nil{t.Fatal(err)}
	second,err:=Open(ctx,path);if err!=nil{t.Fatal(err)};defer second.Close()
	loaded,err:=second.Mission(ctx,"mis");if err!=nil{t.Fatalf("mission after restart: %v",err)}
	if loaded.Name!="Export mission"||loaded.Version!=1{t.Fatalf("loaded=%+v",loaded)}
	if err:=second.Ping(ctx);err!=nil{t.Fatalf("ping after restart: %v",err)}
}

func TestJobLeaseRetryRecovery(t *testing.T){
	s:=openTestStore(t);ctx:=context.Background();now:=time.Now().UTC();job,_:=jobs.New("notify","mis",map[string]string{"status":"approved"},2,now);job.ID="job"
	if err:=s.InsertJob(ctx,s.DB(),job);err!=nil{t.Fatal(err)}
	leased,err:=s.LeaseNextJob(ctx,"worker",time.Second,now);if err!=nil{t.Fatalf("lease: %v",err)}
	if leased.Status!=jobs.Running||leased.Attempts!=1{t.Fatalf("leased=%+v",leased)}
	failed,err:=leased.Fail("worker",errors.New("temporary"),time.Second,now);if err!=nil{t.Fatal(err)}
	if err:=s.SaveJobOutcome(ctx,failed,"worker");err!=nil{t.Fatal(err)}
	if _,err:=s.LeaseNextJob(ctx,"worker",time.Second,now);!errors.Is(err,platform.ErrNotFound){t.Fatalf("job should wait: %v",err)}
	retry,err:=s.LeaseNextJob(ctx,"worker",time.Second,now.Add(time.Second));if err!=nil{t.Fatalf("retry lease: %v",err)}
	if retry.Attempts!=2{t.Fatalf("attempts=%d",retry.Attempts)}
	succeeded,_:=retry.Succeed("worker",now.Add(time.Second));if err:=s.SaveJobOutcome(ctx,succeeded,"worker");err!=nil{t.Fatal(err)}
	stored,err:=s.Job(ctx,"job");if err!=nil||stored.Status!=jobs.Succeeded{t.Fatalf("stored=%+v err=%v",stored,err)}
}

func TestIdempotencyLifecycle(t *testing.T){
	s:=openTestStore(t);ctx:=context.Background();now:=time.Now();record:=IdempotencyRecord{Scope:"mission:mis",Key:"key",RequestHash:"hash",CreatedAt:now,ExpiresAt:now.Add(time.Hour)}
	if err:=s.ClaimIdempotency(ctx,s.DB(),record);err!=nil{t.Fatal(err)}
	if err:=s.ClaimIdempotency(ctx,s.DB(),record);!errors.Is(err,platform.ErrConflict){t.Fatalf("duplicate claim=%v",err)}
	if err:=s.CompleteIdempotency(ctx,s.DB(),record.Scope,record.Key,201,[]byte("response"));err!=nil{t.Fatal(err)}
	loaded,err:=s.Idempotency(ctx,record.Scope,record.Key);if err!=nil{t.Fatal(err)}
	if loaded.ResponseCode!=201||string(loaded.ResponseBody)!="response"{t.Fatalf("loaded=%+v",loaded)}
	if err:=s.CompleteIdempotency(ctx,s.DB(),record.Scope,record.Key,200,nil);!errors.Is(err,platform.ErrConflict){t.Fatalf("double complete=%v",err)}
}

func TestAuditQueryCopiesResults(t *testing.T){
	s:=openTestStore(t);ctx:=context.Background();now:=time.Now();for i:=0;i<3;i++{event,_:=audit.New("actor","request","action","mission","mis","success",map[string]int{"index":i},now.Add(time.Duration(i)*time.Second));event.ID=NewID("audit");if err:=InsertAudit(ctx,s.DB(),event);err!=nil{t.Fatal(err)}}
	values,err:=s.AuditEvents(ctx,audit.Filter{ObjectType:"mission",ObjectID:"mis",Limit:2});if err!=nil{t.Fatal(err)}
	if len(values)!=2{t.Fatalf("len=%d",len(values))}
	if !values[0].CreatedAt.After(values[1].CreatedAt){t.Fatalf("order=%v",values)}
	values[0].Details[0]='X'
	again,err:=s.AuditEvents(ctx,audit.Filter{ObjectID:"mis",Limit:1});if err!=nil{t.Fatal(err)}
	if again[0].Details[0]=='X'{t.Fatal("stored audit details mutated")}
}
