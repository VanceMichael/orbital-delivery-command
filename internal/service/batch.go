package service

import (
	"context"

	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type IncidentItem struct {MissionID string `json:"mission_id"`;Severity incident.Severity `json:"severity"`;Summary string `json:"summary"`}
type BatchIncidentResult struct {Index int `json:"index"`;Incident *incident.Incident `json:"incident,omitempty"`;ErrorCode string `json:"error_code,omitempty"`;ErrorMessage string `json:"error_message,omitempty"`}

func (s *OperationsService) OpenIncidentBatch(ctx context.Context,principal Principal,requestID string,items []IncidentItem)([]BatchIncidentResult,error){
	if len(items)==0{return nil,platform.Wrap(platform.ErrInvalid,"operations.incident_batch","batch","","at least one item required",nil)}
	if len(items)>100{return nil,platform.Wrap(platform.ErrInvalid,"operations.incident_batch","batch","","at most 100 items allowed",nil)}
	results:=make([]BatchIncidentResult,0,len(items))
	for index,item:=range items{
		if err:=ctx.Err();err!=nil{return results,platform.Wrap(platform.ErrUnavailable,"operations.incident_batch","batch","","request cancelled",err)}
		value,err:=s.OpenIncident(ctx,principal,requestID,item.MissionID,item.Severity,item.Summary)
		if err!=nil{results=append(results,BatchIncidentResult{Index:index,ErrorCode:platform.Code(err),ErrorMessage:err.Error()});continue}
		copyValue:=value
		results=append(results,BatchIncidentResult{Index:index,Incident:&copyValue})
	}
	return results,nil
}

func BatchSucceeded(values []BatchIncidentResult)int{count:=0;for _,value:=range values{if value.Incident!=nil{count++}};return count}
func BatchFailed(values []BatchIncidentResult)int{count:=0;for _,value:=range values{if value.Incident==nil{count++}};return count}
