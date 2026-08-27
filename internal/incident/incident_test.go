package incident

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestNewIncidentValidation(t *testing.T) {
	now:=time.Now()
	for _,severity:=range []Severity{Low,Medium,High,Critical}{
		t.Run(string(severity),func(t *testing.T){value,err:=New("mis",severity,"telemetry packet loss",now);if err!=nil{t.Fatalf("new: %v",err)};if value.Status!=Open||value.Version!=1{t.Fatalf("value=%+v",value)}})
	}
	tests:=[]struct{name,mission,summary string;severity Severity}{
		{name:"missing mission",severity:Low,summary:"detailed summary"},
		{name:"short summary",mission:"mis",severity:Low,summary:"short"},
		{name:"blank summary",mission:"mis",severity:Low,summary:"   "},
		{name:"invalid severity",mission:"mis",severity:"urgent",summary:"detailed summary"},
		{name:"blank severity",mission:"mis",summary:"detailed summary"},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if _,err:=New(test.mission,test.severity,test.summary,now);!errors.Is(err,platform.ErrInvalid){t.Fatalf("expected invalid, got %v",err)}})}
}

func TestIncidentLifecycle(t *testing.T) {
	now:=time.Now()
	value:=Incident{ID:"inc",Status:Open,Version:1}
	triaged,err:=value.Transition(Triaged,"operator","",now)
	if err!=nil{t.Fatalf("triage: %v",err)}
	mitigating,err:=triaged.Transition(Mitigating,"controller","",now.Add(time.Hour))
	if err!=nil{t.Fatalf("mitigate: %v",err)}
	resolved,err:=mitigating.Transition(Resolved,"controller","antenna route restored",now.Add(2*time.Hour))
	if err!=nil{t.Fatalf("resolve: %v",err)}
	if resolved.Status!=Resolved||resolved.Version!=4||resolved.Resolution==""{t.Fatalf("resolved=%+v",resolved)}
	tests:=[]struct{name string;from,to Status;actor,resolution string;kind error}{
		{name:"skip triage",from:Open,to:Mitigating,actor:"operator",kind:platform.ErrInvalidState},
		{name:"skip mitigation",from:Triaged,to:Resolved,actor:"operator",resolution:"resolved detail",kind:platform.ErrInvalidState},
		{name:"reopen resolved",from:Resolved,to:Open,actor:"operator",kind:platform.ErrInvalidState},
		{name:"missing owner",from:Open,to:Triaged,kind:platform.ErrInvalid},
		{name:"short resolution",from:Mitigating,to:Resolved,actor:"operator",resolution:"short",kind:platform.ErrInvalid},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){_,err:=(Incident{ID:"inc",Status:test.from}).Transition(test.to,test.actor,test.resolution,now);if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)}})}
}

func TestBlocksDelivery(t *testing.T) {
	tests:=[]struct{name string;values []Incident;want bool}{
		{name:"none"},
		{name:"open low",values:[]Incident{{Severity:Low,Status:Open}}},
		{name:"open medium",values:[]Incident{{Severity:Medium,Status:Open}}},
		{name:"open high",values:[]Incident{{Severity:High,Status:Open}},want:true},
		{name:"triaged critical",values:[]Incident{{Severity:Critical,Status:Triaged}},want:true},
		{name:"mitigating high",values:[]Incident{{Severity:High,Status:Mitigating}},want:true},
		{name:"resolved high",values:[]Incident{{Severity:High,Status:Resolved}}},
		{name:"mixed blocking",values:[]Incident{{Severity:Low,Status:Open},{Severity:Critical,Status:Open}},want:true},
		{name:"mixed resolved",values:[]Incident{{Severity:High,Status:Resolved},{Severity:Critical,Status:Resolved}}},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){if got:=BlocksDelivery(test.values);got!=test.want{t.Fatalf("got=%v want=%v",got,test.want)}})}
}
