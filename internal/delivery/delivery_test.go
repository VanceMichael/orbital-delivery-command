package delivery

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestMilestoneMarkReady(t *testing.T) {
	prior:=[]Milestone{{ID:"one",Code:"contract",Position:1,Status:Completed},{ID:"two",Code:"clearance",Position:2,Status:Completed}}
	value:=Milestone{ID:"three",Code:"payload",Position:3,Status:Pending,Version:5}
	ready,err:=value.MarkReady(prior)
	if err!=nil{t.Fatalf("mark ready: %v",err)}
	if ready.Status!=Ready||ready.Version!=6{t.Fatalf("ready=%+v",ready)}
	blocked:=value
	blocked.Status=Blocked
	if result,err:=blocked.MarkReady(prior);err!=nil||result.Status!=Ready{t.Fatalf("blocked retry=%+v err=%v",result,err)}
	for _,status:=range []Status{Ready,Completed}{
		candidate:=value
		candidate.Status=status
		if _,err:=candidate.MarkReady(prior);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("status %s expected invalid state, got %v",status,err)}
	}
}

func TestMilestonePriorDependency(t *testing.T) {
	value:=Milestone{ID:"three",Code:"payload",Position:3,Status:Pending}
	tests:=[]struct{name string;prior []Milestone;wantErr bool}{
		{name:"none"},
		{name:"all complete",prior:[]Milestone{{Position:1,Code:"one",Status:Completed},{Position:2,Code:"two",Status:Completed}}},
		{name:"first pending",prior:[]Milestone{{Position:1,Code:"one",Status:Pending}},wantErr:true},
		{name:"second ready",prior:[]Milestone{{Position:1,Code:"one",Status:Completed},{Position:2,Code:"two",Status:Ready}},wantErr:true},
		{name:"later ignored",prior:[]Milestone{{Position:4,Code:"later",Status:Pending}}},
		{name:"same ignored",prior:[]Milestone{{Position:3,Code:"same",Status:Pending}}},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){_,err:=value.MarkReady(test.prior);if test.wantErr&&!errors.Is(err,platform.ErrConflict){t.Fatalf("expected conflict, got %v",err)};if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}

func TestCompleteMilestone(t *testing.T) {
	now:=time.Now().UTC()
	value:=Milestone{ID:"m",Status:Ready,Version:10}
	completed,err:=value.Complete(now)
	if err!=nil{t.Fatalf("complete: %v",err)}
	if completed.Status!=Completed||completed.Version!=11||completed.CompletedAt==nil||!completed.CompletedAt.Equal(now){t.Fatalf("completed=%+v",completed)}
	for _,status:=range []Status{Pending,Blocked,Completed}{
		candidate:=value
		candidate.Status=status
		if _,err:=candidate.Complete(now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("status %s expected invalid state, got %v",status,err)}
	}
}

func TestOrderedDoesNotMutateInput(t *testing.T) {
	input:=[]Milestone{{ID:"b",Position:2},{ID:"c",Position:1},{ID:"a",Position:2}}
	result:=Ordered(input)
	if result[0].ID!="c"||result[1].ID!="a"||result[2].ID!="b"{t.Fatalf("order=%v",result)}
	if input[0].ID!="b"||input[1].ID!="c"||input[2].ID!="a"{t.Fatalf("input mutated=%v",input)}
	result[0].ID="changed"
	if input[1].ID!="c"{t.Fatal("result shares input elements unexpectedly")}
}

func TestAllCompleted(t *testing.T) {
	tests:=[]struct{name string;values []Milestone;want bool}{
		{name:"empty"},
		{name:"single completed",values:[]Milestone{{Status:Completed}},want:true},
		{name:"multiple completed",values:[]Milestone{{Status:Completed},{Status:Completed}},want:true},
		{name:"pending",values:[]Milestone{{Status:Completed},{Status:Pending}}},
		{name:"ready",values:[]Milestone{{Status:Ready}}},
		{name:"blocked",values:[]Milestone{{Status:Blocked}}},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if got:=AllCompleted(test.values);got!=test.want{t.Fatalf("got=%v want=%v",got,test.want)}})}
}
