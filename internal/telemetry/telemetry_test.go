package telemetry

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestDigestIsStable(t *testing.T) {
	one:=Digest([]byte("satellite telemetry"))
	two:=Digest([]byte("satellite telemetry"))
	other:=Digest([]byte("satellite telemetry changed"))
	if len(one)!=64{t.Fatalf("digest length=%d",len(one))}
	if one!=two{t.Fatal("same payload produced different digest")}
	if one==other{t.Fatal("different payload produced same digest")}
	if one!=strings.ToLower(one){t.Fatal("digest should be lowercase")}
}

func TestNewAcceptanceValidation(t *testing.T) {
	digest:=Digest([]byte("payload"))
	tests:=[]struct{name,mission,digest string;start,end,count int64;wantErr bool}{
		{name:"one packet",mission:"mis",digest:digest,start:0,end:0,count:1},
		{name:"many packets",mission:"mis",digest:digest,start:10,end:19,count:10},
		{name:"large sequence",mission:"mis",digest:digest,start:100000,end:100999,count:1000},
		{name:"missing mission",digest:digest,start:0,end:0,count:1,wantErr:true},
		{name:"negative start",mission:"mis",digest:digest,start:-1,end:0,count:2,wantErr:true},
		{name:"reversed range",mission:"mis",digest:digest,start:10,end:9,count:0,wantErr:true},
		{name:"wrong count low",mission:"mis",digest:digest,start:10,end:19,count:9,wantErr:true},
		{name:"wrong count high",mission:"mis",digest:digest,start:10,end:19,count:11,wantErr:true},
		{name:"short digest",mission:"mis",digest:"abc",start:0,end:0,count:1,wantErr:true},
		{name:"long digest",mission:"mis",digest:digest+"a",start:0,end:0,count:1,wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){value,err:=New(test.mission,test.start,test.end,test.count,test.digest);if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)};if value.Status!=Pending||value.Version!=1{t.Fatalf("value=%+v",value)}})}
}

func TestAcceptanceDecision(t *testing.T) {
	now:=time.Now().UTC()
	pending:=Acceptance{ID:"tel",Status:Pending,Version:2}
	accepted,err:=pending.Decide("controller",true,"",now)
	if err!=nil{t.Fatalf("accept: %v",err)}
	if accepted.Status!=Accepted||accepted.AcceptedBy!="controller"||accepted.Version!=3{t.Fatalf("accepted=%+v",accepted)}
	if accepted.AcceptedAt==nil||!accepted.AcceptedAt.Equal(now){t.Fatalf("accepted_at=%v",accepted.AcceptedAt)}
	rejected,err:=pending.Decide("controller",false,"checksum mismatch",now)
	if err!=nil{t.Fatalf("reject: %v",err)}
	if rejected.Status!=Rejected||rejected.Reason!="checksum mismatch"{t.Fatalf("rejected=%+v",rejected)}
	tests:=[]struct{name string;value Acceptance;actor string;accepted bool;reason string;kind error}{
		{name:"missing actor",value:pending,accepted:true,kind:platform.ErrInvalid},
		{name:"missing rejection reason",value:pending,actor:"controller",kind:platform.ErrInvalid},
		{name:"accepted already",value:accepted,actor:"controller",accepted:true,kind:platform.ErrInvalidState},
		{name:"rejected already",value:rejected,actor:"controller",accepted:true,kind:platform.ErrInvalidState},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){_,err:=test.value.Decide(test.actor,test.accepted,test.reason,now);if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)}})}
}

func TestContiguousAcceptances(t *testing.T) {
	tests:=[]struct{name string;previous *Acceptance;next Acceptance;wantErr bool}{
		{name:"first",next:Acceptance{MissionID:"mis",SequenceStart:100}},
		{name:"contiguous",previous:&Acceptance{MissionID:"mis",SequenceEnd:99},next:Acceptance{MissionID:"mis",SequenceStart:100}},
		{name:"gap",previous:&Acceptance{MissionID:"mis",SequenceEnd:98},next:Acceptance{MissionID:"mis",SequenceStart:100},wantErr:true},
		{name:"overlap",previous:&Acceptance{MissionID:"mis",SequenceEnd:100},next:Acceptance{MissionID:"mis",SequenceStart:100},wantErr:true},
		{name:"other mission",previous:&Acceptance{MissionID:"one",SequenceEnd:99},next:Acceptance{MissionID:"two",SequenceStart:100},wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){err:=Contiguous(test.previous,test.next);if test.wantErr&&!errors.Is(err,platform.ErrConflict){t.Fatalf("expected conflict, got %v",err)};if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}
