package audit

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestNewAuditEvent(t *testing.T) {
	now:=time.Now()
	value,err:=New("actor","request","mission.create","mission","mis","success",map[string]any{"country":"SG","count":1},now)
	if err!=nil{t.Fatalf("new event: %v",err)}
	if value.ActorID!="actor"||value.RequestID!="request"||value.Action!="mission.create"{t.Fatalf("event=%+v",value)}
	if string(value.Details)!="{\"count\":1,\"country\":\"SG\"}"{t.Fatalf("details=%s",value.Details)}
	if !value.CreatedAt.Equal(now.UTC()){t.Fatalf("created_at=%s",value.CreatedAt)}
}

func TestAuditIdentityValidation(t *testing.T) {
	now:=time.Now()
	base:=[]string{"actor","request","action","mission","mis","success"}
	for index:=range base{
		t.Run(string(rune('a'+index)),func(t *testing.T){values:=append([]string(nil),base...);values[index]="";_,err:=New(values[0],values[1],values[2],values[3],values[4],values[5],nil,now);if !errors.Is(err,platform.ErrInvalid){t.Fatalf("expected invalid, got %v",err)}})
	}
	if _,err:=New("actor","request","action","mission","mis","success",func(){},now);!errors.Is(err,platform.ErrInvalid){t.Fatalf("expected JSON error, got %v",err)}
}

func TestCloneDeepCopiesDetails(t *testing.T) {
	original:=[]Event{{ID:"one",Details:[]byte(`{"value":1}`)},{ID:"two",Details:[]byte(`{"value":2}`)}}
	cloned:=Clone(original)
	if len(cloned)!=2{t.Fatalf("len=%d",len(cloned))}
	cloned[0].ID="changed"
	cloned[0].Details[2]='X'
	if original[0].ID!="one"{t.Fatal("event struct shared")}
	if string(original[0].Details)!=`{"value":1}`{t.Fatalf("details shared: %s",original[0].Details)}
	empty:=Clone(nil)
	if len(empty)!=0{t.Fatalf("empty clone=%v",empty)}
}

func TestFilterNormalize(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name string;value Filter;wantLimit int;wantErr bool}{
		{name:"defaults",wantLimit:50},
		{name:"minimum",value:Filter{Limit:1},wantLimit:1},
		{name:"maximum",value:Filter{Limit:200},wantLimit:200},
		{name:"offset",value:Filter{Offset:100},wantLimit:50},
		{name:"time range",value:Filter{From:&now,To:timePointer(now.Add(time.Hour))},wantLimit:50},
		{name:"negative limit",value:Filter{Limit:-1},wantErr:true},
		{name:"too large",value:Filter{Limit:201},wantErr:true},
		{name:"negative offset",value:Filter{Offset:-1},wantErr:true},
		{name:"reversed time",value:Filter{From:&now,To:timePointer(now.Add(-time.Hour))},wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){value,err:=test.value.Normalize();if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)};if value.Limit!=test.wantLimit{t.Fatalf("limit=%d want=%d",value.Limit,test.wantLimit)}})}
}

func timePointer(value time.Time)*time.Time{return &value}
