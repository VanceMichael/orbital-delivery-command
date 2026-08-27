package compliance

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestCaseReviewLifecycle(t *testing.T) {
	now:=time.Date(2026,8,27,10,0,0,0,time.UTC)
	pending:=Case{ID:"cmp_1",MissionID:"mis_1",Status:Pending,Version:1}
	review,err:=pending.BeginReview("reviewer_1",now)
	if err!=nil{t.Fatalf("begin review: %v",err)}
	if review.Status!=InReview{t.Fatalf("status=%s",review.Status)}
	if review.ReviewerID!="reviewer_1"{t.Fatalf("reviewer=%s",review.ReviewerID)}
	if review.Version!=2{t.Fatalf("version=%d",review.Version)}
	approved,err:=review.Decide(true,"documentation complete",72*time.Hour,now)
	if err!=nil{t.Fatalf("approve: %v",err)}
	if approved.Status!=Approved{t.Fatalf("status=%s",approved.Status)}
	if approved.ExpiresAt==nil{t.Fatal("missing expiry")}
	if got:=approved.ExpiresAt.Sub(now);got!=72*time.Hour{t.Fatalf("validity=%s",got)}
	if err:=approved.Effective(now.Add(71*time.Hour));err!=nil{t.Fatalf("approval should be effective: %v",err)}
	if err:=approved.Effective(now.Add(72*time.Hour));!errors.Is(err,platform.ErrExpired){t.Fatalf("expected expiry boundary, got %v",err)}
}

func TestBeginReviewRejectsInvalidInputs(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name string;value Case;reviewer string;kind error}{
		{name:"blank reviewer",value:Case{ID:"cmp",Status:Pending},kind:platform.ErrInvalid},
		{name:"approved case",value:Case{ID:"cmp",Status:Approved},reviewer:"reviewer",kind:platform.ErrInvalidState},
		{name:"rejected case",value:Case{ID:"cmp",Status:Rejected},reviewer:"reviewer",kind:platform.ErrInvalidState},
		{name:"expired case",value:Case{ID:"cmp",Status:Expired},reviewer:"reviewer",kind:platform.ErrInvalidState},
		{name:"already reviewing",value:Case{ID:"cmp",Status:InReview},reviewer:"reviewer",kind:platform.ErrInvalidState},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			_,err:=test.value.BeginReview(test.reviewer,now)
			if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)}
		})
	}
}

func TestDecisionValidation(t *testing.T) {
	now:=time.Now()
	review:=Case{ID:"cmp",Status:InReview,ReviewerID:"reviewer",Version:4}
	tests:=[]struct{name string;approved bool;reason string;validity time.Duration;want Status;kind error}{
		{name:"approve",approved:true,reason:"all evidence verified",validity:time.Hour,want:Approved},
		{name:"reject",reason:"restricted component",validity:0,want:Rejected},
		{name:"missing approval reason",approved:true,validity:time.Hour,kind:platform.ErrInvalid},
		{name:"missing rejection reason",kind:platform.ErrInvalid},
		{name:"zero validity",approved:true,reason:"approved",kind:platform.ErrInvalid},
		{name:"negative validity",approved:true,reason:"approved",validity:-time.Hour,kind:platform.ErrInvalid},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			value,err:=review.Decide(test.approved,test.reason,test.validity,now)
			if test.kind!=nil{if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)};return}
			if err!=nil{t.Fatalf("unexpected error: %v",err)}
			if value.Status!=test.want{t.Fatalf("status=%s want %s",value.Status,test.want)}
			if value.Version!=5{t.Fatalf("version=%d",value.Version)}
		})
	}
	for _,status:=range []Status{Pending,Approved,Rejected,Expired}{
		value:=review
		value.Status=status
		if _,err:=value.Decide(true,"reason",time.Hour,now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("status %s should reject decision: %v",status,err)}
	}
}

func TestEvidenceValidation(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name,caseID,kind,digest,actor string;wantErr bool}{
		{name:"valid",caseID:"cmp",kind:"end_user_statement",digest:"0123456789abcdef",actor:"operator"},
		{name:"missing case",kind:"statement",digest:"0123456789abcdef",actor:"operator",wantErr:true},
		{name:"missing kind",caseID:"cmp",digest:"0123456789abcdef",actor:"operator",wantErr:true},
		{name:"short digest",caseID:"cmp",kind:"statement",digest:"short",actor:"operator",wantErr:true},
		{name:"missing actor",caseID:"cmp",kind:"statement",digest:"0123456789abcdef",wantErr:true},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			value,err:=NewEvidence(test.caseID,test.kind,test.digest,test.actor,now)
			if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return}
			if err!=nil{t.Fatalf("unexpected error: %v",err)}
			if value.CreatedAt.IsZero(){t.Fatal("missing creation time")}
		})
	}
}
