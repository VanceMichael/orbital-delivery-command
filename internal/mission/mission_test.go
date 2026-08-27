package mission

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestCreateCommandValidation(t *testing.T) {
	tests:=[]struct{name string;command CreateCommand;wantErr bool}{
		{name:"valid export",command:CreateCommand{CustomerID:"cus_1",Name:"SEA observation mission",DestinationCountry:"SG"}},
		{name:"valid domestic",command:CreateCommand{CustomerID:"cus_1",Name:"domestic mission",DestinationCountry:"CN"}},
		{name:"missing customer",command:CreateCommand{Name:"SEA observation mission",DestinationCountry:"SG"},wantErr:true},
		{name:"blank customer",command:CreateCommand{CustomerID:"  ",Name:"SEA observation mission",DestinationCountry:"SG"},wantErr:true},
		{name:"short name",command:CreateCommand{CustomerID:"cus_1",Name:"x",DestinationCountry:"SG"},wantErr:true},
		{name:"blank name",command:CreateCommand{CustomerID:"cus_1",Name:"   ",DestinationCountry:"SG"},wantErr:true},
		{name:"short country",command:CreateCommand{CustomerID:"cus_1",Name:"SEA observation mission",DestinationCountry:"S"},wantErr:true},
		{name:"long country",command:CreateCommand{CustomerID:"cus_1",Name:"SEA observation mission",DestinationCountry:"SGP"},wantErr:true},
		{name:"blank country",command:CreateCommand{CustomerID:"cus_1",Name:"SEA observation mission"},wantErr:true},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			err:=test.command.Validate()
			if test.wantErr&&!errors.Is(err,platform.ErrInvalid){t.Fatalf("expected invalid error, got %v",err)}
			if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}
		})
	}
}

func TestMissionTransitionMatrix(t *testing.T) {
	now:=time.Date(2026,8,27,9,0,0,0,time.UTC)
	tests:=[]struct{name string;from Status;to Status;allowed bool}{
		{name:"draft to review",from:Draft,to:UnderReview,allowed:true},
		{name:"draft cancellation",from:Draft,to:Cancelled,allowed:true},
		{name:"review to active",from:UnderReview,to:Active,allowed:true},
		{name:"review cancellation",from:UnderReview,to:Cancelled,allowed:true},
		{name:"active to integration",from:Active,to:Integrating,allowed:true},
		{name:"active cancellation",from:Active,to:Cancelled,allowed:true},
		{name:"integration to ready",from:Integrating,to:ReadyToLaunch,allowed:true},
		{name:"integration cancellation",from:Integrating,to:Cancelled,allowed:true},
		{name:"ready to launched",from:ReadyToLaunch,to:Launched,allowed:true},
		{name:"ready cancellation",from:ReadyToLaunch,to:Cancelled,allowed:true},
		{name:"launched to delivered",from:Launched,to:Delivered,allowed:true},
		{name:"draft to active",from:Draft,to:Active},
		{name:"review to integration",from:UnderReview,to:Integrating},
		{name:"active to launched",from:Active,to:Launched},
		{name:"integration to delivered",from:Integrating,to:Delivered},
		{name:"launched cancellation",from:Launched,to:Cancelled},
		{name:"delivered cancellation",from:Delivered,to:Cancelled},
		{name:"cancelled activation",from:Cancelled,to:Active},
		{name:"same state",from:Active,to:Active},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			value:=Mission{ID:"mis_1",Status:test.from,Version:7,UpdatedAt:now.Add(-time.Hour)}
			next,err:=value.Transition(test.to,now)
			if test.allowed{
				if err!=nil{t.Fatalf("transition failed: %v",err)}
				if next.Status!=test.to{t.Fatalf("status=%s want %s",next.Status,test.to)}
				if next.Version!=8{t.Fatalf("version=%d",next.Version)}
				if !next.UpdatedAt.Equal(now){t.Fatalf("updated_at=%s",next.UpdatedAt)}
				return
			}
			if !errors.Is(err,platform.ErrInvalidState){t.Fatalf("expected invalid state, got %v",err)}
			if next.ID!=""{t.Fatalf("failed transition returned value: %+v",next)}
		})
	}
}

func TestLaunchReadinessRequiresAllDependencies(t *testing.T) {
	value:=Mission{ID:"mis_1",Status:Integrating}
	tests:=[]struct{name string;compliance,payload,window,launch bool;wantErr bool}{
		{name:"all ready",compliance:true,payload:true,window:true,launch:true},
		{name:"missing compliance",payload:true,window:true,launch:true,wantErr:true},
		{name:"missing payload",compliance:true,window:true,launch:true,wantErr:true},
		{name:"missing window",compliance:true,payload:true,launch:true,wantErr:true},
		{name:"missing launch",compliance:true,payload:true,window:true,wantErr:true},
		{name:"missing all",wantErr:true},
		{name:"only compliance",compliance:true,wantErr:true},
		{name:"only payload",payload:true,wantErr:true},
		{name:"only window",window:true,wantErr:true},
		{name:"only launch",launch:true,wantErr:true},
	}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			err:=value.ValidateLaunchReadiness(test.compliance,test.payload,test.window,test.launch)
			if test.wantErr&&!errors.Is(err,platform.ErrConflict){t.Fatalf("expected conflict, got %v",err)}
			if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}
		})
	}
	value.Status=Active
	if err:=value.ValidateLaunchReadiness(true,true,true,true);!errors.Is(err,platform.ErrInvalidState){t.Fatalf("expected state error, got %v",err)}
}

func TestRequiresExportClearance(t *testing.T) {
	tests:=[]struct{country string;required bool}{{"CN",false},{"SG",true},{"TH",true},{"ID",true},{"MY",true},{"VN",true},{"PH",true},{"LA",true},{"KH",true},{"BN",true}}
	for _,test:=range tests{
		t.Run(test.country,func(t *testing.T){
			value:=Mission{DestinationCountry:test.country}
			if got:=value.RequiresExportClearance();got!=test.required{t.Fatalf("required=%v want %v",got,test.required)}
		})
	}
}
