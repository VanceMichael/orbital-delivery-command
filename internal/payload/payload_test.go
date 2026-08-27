package payload

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestNewRevisionValidation(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name,mission,digest string;number int;mass,power int64;wantErr bool}{
		{name:"valid",mission:"mis",number:1,digest:"0123456789abcdef",mass:100,power:200},
		{name:"later revision",mission:"mis",number:9,digest:"fedcba9876543210",mass:1,power:1},
		{name:"missing mission",number:1,digest:"0123456789abcdef",mass:100,power:200,wantErr:true},
		{name:"zero number",mission:"mis",digest:"0123456789abcdef",mass:100,power:200,wantErr:true},
		{name:"negative number",mission:"mis",number:-1,digest:"0123456789abcdef",mass:100,power:200,wantErr:true},
		{name:"short digest",mission:"mis",number:1,digest:"short",mass:100,power:200,wantErr:true},
		{name:"blank digest",mission:"mis",number:1,mass:100,power:200,wantErr:true},
		{name:"zero mass",mission:"mis",number:1,digest:"0123456789abcdef",power:200,wantErr:true},
		{name:"negative mass",mission:"mis",number:1,digest:"0123456789abcdef",mass:-1,power:200,wantErr:true},
		{name:"zero power",mission:"mis",number:1,digest:"0123456789abcdef",mass:100,wantErr:true},
		{name:"negative power",mission:"mis",number:1,digest:"0123456789abcdef",mass:100,power:-1,wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){value,err:=NewRevision(test.mission,test.number,test.digest,test.mass,test.power,now);if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)};if value.Status!=Draft||value.Version!=1{t.Fatalf("value=%+v",value)}})}
}

func TestRevisionLifecycle(t *testing.T) {
	now:=time.Now()
	value:=Revision{ID:"pay",Status:Draft,Version:1}
	frozen,err:=value.Transition(Frozen,now)
	if err!=nil{t.Fatalf("freeze: %v",err)}
	approved,err:=frozen.Transition(Approved,now.Add(time.Hour))
	if err!=nil{t.Fatalf("approve: %v",err)}
	superseded,err:=approved.Transition(Superseded,now.Add(2*time.Hour))
	if err!=nil{t.Fatalf("supersede: %v",err)}
	if superseded.Version!=4{t.Fatalf("version=%d",superseded.Version)}
	tests:=[]struct{from,to Status}{{Draft,Approved},{Draft,Superseded},{Frozen,Draft},{Frozen,Superseded},{Approved,Draft},{Approved,Frozen},{Superseded,Draft},{Superseded,Approved}}
	for _,test:=range tests{t.Run(string(test.from)+"_to_"+string(test.to),func(t *testing.T){if _,err:= (Revision{ID:"pay",Status:test.from}).Transition(test.to,now);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("expected state error, got %v",err)}})}
}

func TestRevisionFitsEnvelope(t *testing.T) {
	value:=Revision{ID:"pay",MassGrams:1000,PowerMilliwatts:500}
	tests:=[]struct{name string;mass,power int64;wantErr bool}{{"larger",2000,1000,false},{"exact",1000,500,false},{"mass small",999,500,true},{"power small",1000,499,true},{"both small",1,1,true}}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){err:=value.Fits(test.mass,test.power);if test.wantErr&&!errors.Is(err,platform.ErrCapacity){t.Fatalf("expected capacity error, got %v",err)};if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}

func TestNextNumber(t *testing.T) {
	tests:=[]struct{name string;values []Revision;want int}{
		{name:"empty",want:1},
		{name:"one",values:[]Revision{{Number:1}},want:2},
		{name:"unordered",values:[]Revision{{Number:4},{Number:2},{Number:9},{Number:1}},want:10},
		{name:"duplicates",values:[]Revision{{Number:2},{Number:2}},want:3},
		{name:"zero entries",values:[]Revision{{Number:0},{Number:0}},want:1},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if got:=NextNumber(test.values);got!=test.want{t.Fatalf("got=%d want=%d",got,test.want)}})}
}
