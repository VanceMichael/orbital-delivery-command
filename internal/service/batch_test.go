package service

import (
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestBatchCounters(t *testing.T){
	values:=[]BatchIncidentResult{{Incident:&incident.Incident{}},{ErrorCode:"invalid"},{Incident:&incident.Incident{}},{ErrorCode:"not_found"}}
	if got:=BatchSucceeded(values);got!=2{t.Fatalf("success=%d",got)}
	if got:=BatchFailed(values);got!=2{t.Fatalf("failed=%d",got)}
}

func TestOpenIncidentBatchValidatesBoundsAndCancellation(t *testing.T){
	var service *OperationsService
	principal:=Principal{UserID:"operator",Role:auth.Operator}
	if _,err:=service.OpenIncidentBatch(context.Background(),principal,"request",nil);!errors.Is(err,platform.ErrInvalid){t.Fatalf("empty error=%v",err)}
	items:=make([]IncidentItem,101)
	if _,err:=service.OpenIncidentBatch(context.Background(),principal,"request",items);!errors.Is(err,platform.ErrInvalid){t.Fatalf("large error=%v",err)}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	if _,err:=service.OpenIncidentBatch(ctx,principal,"request",[]IncidentItem{{MissionID:"mis"}});err==nil{t.Fatal("cancelled context accepted")}
}
