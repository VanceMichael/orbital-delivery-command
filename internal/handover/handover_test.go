package handover

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestNewBatchNormalizesAndValidates(t *testing.T){
	now:=time.Date(2026,8,27,14,0,0,0,time.FixedZone("CST",8*60*60))
	value,err:=NewBatch(" mission-1 "," sea-partner ",3,now)
	if err!=nil{t.Fatalf("new batch: %v",err)}
	if value.MissionID!="mission-1"{t.Fatalf("mission=%q",value.MissionID)}
	if value.PartnerCode!="SEA-PARTNER"{t.Fatalf("partner=%q",value.PartnerCode)}
	if value.Status!=BatchOpen{t.Fatalf("status=%s",value.Status)}
	if value.ExpectedItems!=3{t.Fatalf("expected=%d",value.ExpectedItems)}
	if value.Version!=1{t.Fatalf("version=%d",value.Version)}
	if value.CreatedAt.Location()!=time.UTC{t.Fatalf("created location=%s",value.CreatedAt.Location())}

	tests:=[]struct{name,mission,partner string;expected int}{
		{name:"missing mission",partner:"PARTNER",expected:1},
		{name:"blank mission",mission:"  ",partner:"PARTNER",expected:1},
		{name:"short partner",mission:"mission",partner:"AB",expected:1},
		{name:"long partner",mission:"mission",partner:strings.Repeat("A",21),expected:1},
		{name:"zero expected",mission:"mission",partner:"PARTNER"},
		{name:"negative expected",mission:"mission",partner:"PARTNER",expected:-1},
		{name:"over maximum",mission:"mission",partner:"PARTNER",expected:501},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			_,err:=NewBatch(test.mission,test.partner,test.expected,now)
			if !errors.Is(err,platform.ErrInvalid){t.Fatalf("expected invalid error, got %v",err)}
		})
	}
}

func TestNewItemValidatesRequiredFields(t *testing.T){
	now:=time.Now()
	digest:=strings.Repeat("a",64)
	value,err:=NewItem(" batch "," external-1 "," telemetry "," "+digest+" ",now)
	if err!=nil{t.Fatalf("new item: %v",err)}
	if value.BatchID!="batch"||value.ExternalRef!="external-1"||value.Kind!="telemetry"{t.Fatalf("value=%+v",value)}
	if value.Digest!=digest||value.Status!=ItemPending||value.Version!=1{t.Fatalf("value=%+v",value)}

	tests:=[]struct{name,batch,external,kind,digest string}{
		{name:"missing batch",external:"ext",kind:"kind",digest:digest},
		{name:"missing external",batch:"batch",kind:"kind",digest:digest},
		{name:"missing kind",batch:"batch",external:"ext",digest:digest},
		{name:"short digest",batch:"batch",external:"ext",kind:"kind",digest:"short"},
		{name:"long digest",batch:"batch",external:"ext",kind:"kind",digest:digest+"a"},
		{name:"blank digest",batch:"batch",external:"ext",kind:"kind",digest:""},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			_,err:=NewItem(test.batch,test.external,test.kind,test.digest,now)
			if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)}
		})
	}
}

func TestBatchStartReviewRequiresExactItemCount(t *testing.T){
	now:=time.Now()
	batch:=Batch{ID:"batch",Status:BatchOpen,ExpectedItems:3,Version:1}
	next,err:=batch.StartReview(3,now)
	if err!=nil{t.Fatalf("start review: %v",err)}
	if next.Status!=BatchReviewing||next.Version!=2{t.Fatalf("next=%+v",next)}
	for _,count:=range []int{0,1,2,4,100}{
		t.Run(string(rune('a'+count%20)),func(t *testing.T){
			_,err:=batch.StartReview(count,now)
			if !errors.Is(err,platform.ErrConflict){t.Fatalf("count %d error=%v",count,err)}
		})
	}
	for _,status:=range []BatchStatus{BatchReviewing,BatchCompleted,BatchCancelled}{
		candidate:=batch
		candidate.Status=status
		if _,err:=candidate.StartReview(3,now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("status %s error=%v",status,err)}
	}
}

func TestItemDecisionLifecycle(t *testing.T){
	now:=time.Now().UTC()
	pending:=Item{ID:"item",BatchID:"batch",Status:ItemPending,Version:4}
	accepted,err:=pending.Decide(true,"ignored reason",now)
	if err!=nil{t.Fatalf("accept: %v",err)}
	if accepted.Status!=ItemAccepted||accepted.AcceptedAt==nil||accepted.RejectionReason!=""{t.Fatalf("accepted=%+v",accepted)}
	if accepted.Version!=5||!accepted.UpdatedAt.Equal(now){t.Fatalf("accepted=%+v",accepted)}
	rejected,err:=pending.Decide(false,"checksum does not match manifest",now)
	if err!=nil{t.Fatalf("reject: %v",err)}
	if rejected.Status!=ItemRejected||rejected.AcceptedAt!=nil||rejected.RejectionReason==""{t.Fatalf("rejected=%+v",rejected)}

	if _,err:=pending.Decide(false,"short",now);!errors.Is(err,platform.ErrInvalid){t.Fatalf("short reason error=%v",err)}
	if _,err:=accepted.Decide(false,"detailed reason",now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("accepted repeat=%v",err)}
	if _,err:=rejected.Decide(true,"",now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("rejected repeat=%v",err)}
}

func TestBatchApplyDecisionAndCompletion(t *testing.T){
	now:=time.Now()
	batch:=Batch{ID:"batch",Status:BatchReviewing,ExpectedItems:2,Version:2}
	first:=Item{ID:"one",BatchID:"batch",Status:ItemPending,Version:1}
	firstAccepted,_:=first.Decide(true,"",now)
	afterFirst,err:=batch.ApplyDecision(first,firstAccepted)
	if err!=nil{t.Fatalf("apply first: %v",err)}
	if afterFirst.AcceptedItems!=1||afterFirst.RejectedItems!=0{t.Fatalf("batch=%+v",afterFirst)}
	if _,err:=afterFirst.Complete(now);!errors.Is(err,platform.ErrConflict){t.Fatalf("premature complete=%v",err)}

	second:=Item{ID:"two",BatchID:"batch",Status:ItemPending,Version:1}
	secondRejected,_:=second.Decide(false,"operator rejected damaged package",now)
	afterSecond,err:=afterFirst.ApplyDecision(second,secondRejected)
	if err!=nil{t.Fatalf("apply second: %v",err)}
	if afterSecond.AcceptedItems!=1||afterSecond.RejectedItems!=1{t.Fatalf("batch=%+v",afterSecond)}
	completed,err:=afterSecond.Complete(now)
	if err!=nil{t.Fatalf("complete: %v",err)}
	if completed.Status!=BatchCompleted{t.Fatalf("status=%s",completed.Status)}
	if completed.Successful(){t.Fatal("partially rejected batch marked successful")}

	allAccepted:=Batch{Status:BatchCompleted,ExpectedItems:2,AcceptedItems:2}
	if !allAccepted.Successful(){t.Fatal("all accepted batch not successful")}
}

func TestApplyDecisionRejectsOwnershipAndCountViolations(t *testing.T){
	now:=time.Now()
	pending:=Item{ID:"item",BatchID:"batch",Status:ItemPending}
	accepted,_:=pending.Decide(true,"",now)
	tests:=[]struct{name string;batch Batch;previous,next Item;kind error}{
		{name:"batch not reviewing",batch:Batch{ID:"batch",Status:BatchOpen,ExpectedItems:1},previous:pending,next:accepted,kind:platform.ErrInvalidState},
		{name:"other batch",batch:Batch{ID:"other",Status:BatchReviewing,ExpectedItems:1},previous:pending,next:accepted,kind:platform.ErrConflict},
		{name:"different item",batch:Batch{ID:"batch",Status:BatchReviewing,ExpectedItems:1},previous:pending,next:Item{ID:"other",BatchID:"batch",Status:ItemAccepted},kind:platform.ErrConflict},
		{name:"previous accepted",batch:Batch{ID:"batch",Status:BatchReviewing,ExpectedItems:1},previous:accepted,next:accepted,kind:platform.ErrConflict},
		{name:"next pending",batch:Batch{ID:"batch",Status:BatchReviewing,ExpectedItems:1},previous:pending,next:pending,kind:platform.ErrInvalid},
		{name:"count exceeded",batch:Batch{ID:"batch",Status:BatchReviewing,ExpectedItems:1,AcceptedItems:1},previous:pending,next:accepted,kind:platform.ErrConflict},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			_,err:=test.batch.ApplyDecision(test.previous,test.next)
			if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)}
		})
	}
}
