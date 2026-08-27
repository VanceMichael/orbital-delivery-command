package resource

import (
	"sort"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Search struct {Site string;From time.Time;To time.Time;MinimumCapacity int;Limit int;Offset int}

func (s Search) Normalize()(Search,error){
	if s.Limit==0{s.Limit=50}
	if s.Limit<1||s.Limit>200||s.Offset<0{return Search{},platform.Wrap(platform.ErrInvalid,"resource.search","window","","invalid pagination",nil)}
	if !s.From.IsZero()&&!s.To.IsZero()&&!s.From.Before(s.To){return Search{},platform.Wrap(platform.ErrInvalid,"resource.search","window","","invalid time range",nil)}
	if s.MinimumCapacity<0{return Search{},platform.Wrap(platform.ErrInvalid,"resource.search","window","","minimum capacity cannot be negative",nil)}
	return s,nil
}

func FilterWindows(values []IntegrationWindow,search Search)([]IntegrationWindow,error){
	normalized,err:=search.Normalize()
	if err!=nil{return nil,err}
	filtered:=make([]IntegrationWindow,0,len(values))
	for _,value:=range values{
		if normalized.Site!=""&&value.Site!=normalized.Site{continue}
		if !normalized.From.IsZero()&&!value.EndsAt.After(normalized.From){continue}
		if !normalized.To.IsZero()&&!value.StartsAt.Before(normalized.To){continue}
		if value.Capacity-value.Reserved<normalized.MinimumCapacity{continue}
		filtered=append(filtered,value)
	}
	sort.Slice(filtered,func(i,j int)bool{if filtered[i].StartsAt.Equal(filtered[j].StartsAt){return filtered[i].ID<filtered[j].ID};return filtered[i].StartsAt.Before(filtered[j].StartsAt)})
	if normalized.Offset>=len(filtered){return []IntegrationWindow{},nil}
	end:=normalized.Offset+normalized.Limit
	if end>len(filtered){end=len(filtered)}
	return append([]IntegrationWindow(nil),filtered[normalized.Offset:end]...),nil
}
