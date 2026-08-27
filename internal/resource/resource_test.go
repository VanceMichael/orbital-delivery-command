package resource

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestWindowConstructionAndOverlap(t *testing.T) {
	base:=time.Date(2026,9,1,8,0,0,0,time.UTC)
	window,err:=NewWindow("w1","Beijing","A",base,base.Add(4*time.Hour),2)
	if err!=nil{t.Fatalf("new window: %v",err)}
	if window.Status!=WindowOpen||window.Version!=1{t.Fatalf("unexpected window: %+v",window)}
	tests:=[]struct{name string;other IntegrationWindow;overlap bool}{
		{name:"same interval",other:IntegrationWindow{Site:"Beijing",Bay:"A",StartsAt:base,EndsAt:base.Add(4*time.Hour)},overlap:true},
		{name:"inside",other:IntegrationWindow{Site:"Beijing",Bay:"A",StartsAt:base.Add(time.Hour),EndsAt:base.Add(2*time.Hour)},overlap:true},
		{name:"cross start",other:IntegrationWindow{Site:"Beijing",Bay:"A",StartsAt:base.Add(-time.Hour),EndsAt:base.Add(time.Hour)},overlap:true},
		{name:"touch end",other:IntegrationWindow{Site:"Beijing",Bay:"A",StartsAt:base.Add(4*time.Hour),EndsAt:base.Add(5*time.Hour)}},
		{name:"touch start",other:IntegrationWindow{Site:"Beijing",Bay:"A",StartsAt:base.Add(-time.Hour),EndsAt:base}},
		{name:"different bay",other:IntegrationWindow{Site:"Beijing",Bay:"B",StartsAt:base,EndsAt:base.Add(4*time.Hour)}},
		{name:"different site",other:IntegrationWindow{Site:"Hainan",Bay:"A",StartsAt:base,EndsAt:base.Add(4*time.Hour)}},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if got:=window.Overlaps(test.other);got!=test.overlap{t.Fatalf("overlap=%v want %v",got,test.overlap)}})}
}

func TestNewWindowRejectsInvalidValues(t *testing.T) {
	now:=time.Now()
	tests:=[]struct{name,id,site,bay string;start,end time.Time;capacity int}{
		{name:"missing id",site:"site",bay:"A",start:now,end:now.Add(time.Hour),capacity:1},
		{name:"missing site",id:"w",bay:"A",start:now,end:now.Add(time.Hour),capacity:1},
		{name:"missing bay",id:"w",site:"site",start:now,end:now.Add(time.Hour),capacity:1},
		{name:"equal time",id:"w",site:"site",bay:"A",start:now,end:now,capacity:1},
		{name:"reversed time",id:"w",site:"site",bay:"A",start:now,end:now.Add(-time.Hour),capacity:1},
		{name:"zero capacity",id:"w",site:"site",bay:"A",start:now,end:now.Add(time.Hour)},
		{name:"negative capacity",id:"w",site:"site",bay:"A",start:now,end:now.Add(time.Hour),capacity:-1},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if _,err:=NewWindow(test.id,test.site,test.bay,test.start,test.end,test.capacity);!errors.Is(err,platform.ErrInvalid){t.Fatalf("expected invalid, got %v",err)}})}
}

func TestWindowReservationCapacity(t *testing.T) {
	value:=IntegrationWindow{ID:"w",Capacity:2,Status:WindowOpen,Version:3}
	first,err:=value.Reserve()
	if err!=nil{t.Fatalf("first reserve: %v",err)}
	if first.Reserved!=1||first.Status!=WindowOpen||first.Version!=4{t.Fatalf("first=%+v",first)}
	second,err:=first.Reserve()
	if err!=nil{t.Fatalf("second reserve: %v",err)}
	if second.Reserved!=2||second.Status!=WindowReserved||second.Version!=5{t.Fatalf("second=%+v",second)}
	if _,err:=second.Reserve();!errors.Is(err,platform.ErrCapacity){t.Fatalf("expected capacity error, got %v",err)}
	closed:=value
	closed.Status=WindowClosed
	if _,err:=closed.Reserve();!errors.Is(err,platform.ErrConflict){t.Fatalf("expected closed conflict, got %v",err)}
}

func TestLaunchResourceEnvelopeAndCapacity(t *testing.T) {
	value:=LaunchResource{ID:"launch",MaxMassGrams:1000,MaxPowerMilliwatts:500,Capacity:2,Version:1}
	tests:=[]struct{name string;mass,power int64;kind error}{
		{name:"within envelope",mass:900,power:400},
		{name:"exact envelope",mass:1000,power:500},
		{name:"mass exceeded",mass:1001,power:400,kind:platform.ErrCapacity},
		{name:"power exceeded",mass:900,power:501,kind:platform.ErrCapacity},
		{name:"both exceeded",mass:2000,power:1000,kind:platform.ErrCapacity},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){result,err:=value.Reserve(test.mass,test.power);if test.kind!=nil{if !errors.Is(err,test.kind){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)};if result.Reserved!=1||result.Version!=2{t.Fatalf("result=%+v",result)}})}
	full:=value
	full.Reserved=2
	if _,err:=full.Reserve(1,1);!errors.Is(err,platform.ErrCapacity){t.Fatalf("expected full capacity, got %v",err)}
}

func TestValidatePair(t *testing.T) {
	launch:=LaunchResource{ID:"l",LaunchAt:time.Date(2026,9,2,10,0,0,0,time.UTC)}
	tests:=[]struct{name string;end time.Time;wantErr bool}{
		{name:"before launch",end:launch.LaunchAt.Add(-time.Hour)},
		{name:"at launch",end:launch.LaunchAt},
		{name:"after launch",end:launch.LaunchAt.Add(time.Nanosecond),wantErr:true},
		{name:"day after launch",end:launch.LaunchAt.Add(24*time.Hour),wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){err:=ValidatePair(IntegrationWindow{ID:"w",EndsAt:test.end},launch);if test.wantErr&&!errors.Is(err,platform.ErrConflict){t.Fatalf("expected conflict, got %v",err)};if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}
