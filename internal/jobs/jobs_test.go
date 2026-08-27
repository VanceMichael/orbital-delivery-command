package jobs

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestNewJobValidation(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name,kind,object string;payload any;attempts int;wantErr bool}{
		{name:"valid map",kind:"notify",object:"mis",payload:map[string]any{"value":1},attempts:3},
		{name:"valid struct",kind:"notify",object:"mis",payload:struct{Name string}{"mission"},attempts:1},
		{name:"valid nil",kind:"notify",object:"mis",payload:nil,attempts:1},
		{name:"missing kind",object:"mis",attempts:1,wantErr:true},
		{name:"missing object",kind:"notify",attempts:1,wantErr:true},
		{name:"zero attempts",kind:"notify",object:"mis",wantErr:true},
		{name:"negative attempts",kind:"notify",object:"mis",attempts:-1,wantErr:true},
		{name:"invalid payload",kind:"notify",object:"mis",payload:func(){},attempts:1,wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){value,err:=New(test.kind,test.object,test.payload,test.attempts,now);if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)};if value.Status!=Queued||value.Attempts!=0||value.AvailableAt.IsZero(){t.Fatalf("value=%+v",value)}})}
}

func TestLeaseLifecycle(t *testing.T) {
	now:=time.Now().UTC()
	value:=Job{ID:"job",Status:Queued,MaxAttempts:3,AvailableAt:now}
	leased,err:=value.Lease("worker-1",time.Minute,now)
	if err!=nil{t.Fatalf("lease: %v",err)}
	if leased.Status!=Running||leased.LeaseOwner!="worker-1"||leased.Attempts!=1{t.Fatalf("leased=%+v",leased)}
	if leased.LeaseUntil==nil||!leased.LeaseUntil.Equal(now.Add(time.Minute)){t.Fatalf("lease_until=%v",leased.LeaseUntil)}
	completed,err:=leased.Succeed("worker-1",now.Add(time.Second))
	if err!=nil{t.Fatalf("succeed: %v",err)}
	if completed.Status!=Succeeded||completed.LeaseOwner!=""||completed.LeaseUntil!=nil{t.Fatalf("completed=%+v",completed)}
	if _,err:=leased.Succeed("worker-2",now);!errors.Is(err,platform.ErrConflict){t.Fatalf("expected owner conflict, got %v",err)}
}

func TestLeaseValidation(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name string;value Job;owner string;duration time.Duration;kind error}{
		{name:"future queued",value:Job{Status:Queued,AvailableAt:now.Add(time.Hour)},owner:"worker",duration:time.Second,kind:platform.ErrConflict},
		{name:"future retry",value:Job{Status:RetryWait,AvailableAt:now.Add(time.Hour)},owner:"worker",duration:time.Second,kind:platform.ErrConflict},
		{name:"running",value:Job{Status:Running,AvailableAt:now},owner:"worker",duration:time.Second,kind:platform.ErrInvalidState},
		{name:"succeeded",value:Job{Status:Succeeded,AvailableAt:now},owner:"worker",duration:time.Second,kind:platform.ErrInvalidState},
		{name:"failed",value:Job{Status:Failed,AvailableAt:now},owner:"worker",duration:time.Second,kind:platform.ErrInvalidState},
		{name:"cancelled",value:Job{Status:Cancelled,AvailableAt:now},owner:"worker",duration:time.Second,kind:platform.ErrInvalidState},
		{name:"missing owner",value:Job{Status:Queued,AvailableAt:now},duration:time.Second,kind:platform.ErrInvalid},
		{name:"zero duration",value:Job{Status:Queued,AvailableAt:now},owner:"worker",kind:platform.ErrInvalid},
		{name:"negative duration",value:Job{Status:Queued,AvailableAt:now},owner:"worker",duration:-time.Second,kind:platform.ErrInvalid},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){_,err:=test.value.Lease(test.owner,test.duration,now);if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)}})}
}

func TestFailureBackoffAndPermanentFailure(t *testing.T) {
	now:=time.Now().UTC()
	base:=time.Second
	for attempt:=1;attempt<=4;attempt++{
		value:=Job{ID:"job",Status:Running,LeaseOwner:"worker",Attempts:attempt,MaxAttempts:5}
		failed,err:=value.Fail("worker",fmt.Errorf("failure %d",attempt),base,now)
		if err!=nil{t.Fatalf("attempt %d: %v",attempt,err)}
		if failed.Status!=RetryWait{t.Fatalf("attempt %d status=%s",attempt,failed.Status)}
		want:=base*time.Duration(1<<(attempt-1))
		if got:=failed.AvailableAt.Sub(now);got!=want{t.Fatalf("attempt %d backoff=%s want %s",attempt,got,want)}
		if failed.LeaseOwner!=""||failed.LeaseUntil!=nil{t.Fatalf("attempt %d lease retained",attempt)}
	}
	final:=Job{ID:"job",Status:Running,LeaseOwner:"worker",Attempts:5,MaxAttempts:5}
	failed,err:=final.Fail("worker",errors.New("permanent"),base,now)
	if err!=nil{t.Fatalf("final fail: %v",err)}
	if failed.Status!=Failed{t.Fatalf("status=%s",failed.Status)}
	if failed.LastError!="permanent"{t.Fatalf("last_error=%s",failed.LastError)}
	if _,err:=final.Fail("other",errors.New("failure"),base,now);!errors.Is(err,platform.ErrConflict){t.Fatalf("expected owner conflict, got %v",err)}
}
