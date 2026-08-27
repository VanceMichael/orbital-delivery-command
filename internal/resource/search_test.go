package resource

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestSearchNormalize(t *testing.T){
	now:=time.Now()
	tests:=[]struct{name string;value Search;limit int;wantErr bool}{{"defaults",Search{},50,false},{"custom",Search{Limit:10,Offset:2},10,false},{"max",Search{Limit:200},200,false},{"negative limit",Search{Limit:-1},0,true},{"too large",Search{Limit:201},0,true},{"negative offset",Search{Offset:-1},0,true},{"negative capacity",Search{MinimumCapacity:-1},0,true},{"reversed",Search{From:now,To:now.Add(-time.Hour)},0,true},{"equal",Search{From:now,To:now},0,true}}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){value,err:=test.value.Normalize();if test.wantErr{if !errors.Is(err,platform.ErrInvalid){t.Fatalf("error=%v",err)};return};if err!=nil{t.Fatalf("unexpected: %v",err)};if value.Limit!=test.limit{t.Fatalf("limit=%d",value.Limit)}})}
}

func TestFilterWindowsSortsPaginatesAndCopies(t *testing.T){
	base:=time.Date(2026,9,1,8,0,0,0,time.UTC)
	values:=[]IntegrationWindow{{ID:"b",Site:"Beijing",StartsAt:base.Add(2*time.Hour),EndsAt:base.Add(3*time.Hour),Capacity:2,Reserved:0},{ID:"a",Site:"Beijing",StartsAt:base,EndsAt:base.Add(time.Hour),Capacity:2,Reserved:1},{ID:"c",Site:"Hainan",StartsAt:base,EndsAt:base.Add(time.Hour),Capacity:3,Reserved:0},{ID:"d",Site:"Beijing",StartsAt:base.Add(4*time.Hour),EndsAt:base.Add(5*time.Hour),Capacity:1,Reserved:1}}
	result,err:=FilterWindows(values,Search{Site:"Beijing",MinimumCapacity:1,Limit:10});if err!=nil{t.Fatal(err)}
	if len(result)!=2||result[0].ID!="a"||result[1].ID!="b"{t.Fatalf("result=%v",result)}
	result[0].ID="changed";if values[1].ID!="a"{t.Fatal("input mutated")}
	result,err=FilterWindows(values,Search{From:base.Add(time.Hour),To:base.Add(4*time.Hour),Limit:1});if err!=nil{t.Fatal(err)};if len(result)!=1||result[0].ID!="b"{t.Fatalf("time result=%v",result)}
	result,err=FilterWindows(values,Search{Offset:50});if err!=nil||len(result)!=0{t.Fatalf("offset result=%v err=%v",result,err)}
}
