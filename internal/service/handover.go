package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/handover"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type HandoverItemCommand struct {
	ExternalRef string
	Kind string
	Digest string
}

type HandoverService struct {
	store *store.Store
	now func() time.Time
}

func NewHandoverService(database *store.Store)*HandoverService{
	return &HandoverService{store:database,now:time.Now}
}

func (s *HandoverService) CreateBatch(ctx context.Context,principal Principal,requestID,missionID,partnerCode string,commands []HandoverItemCommand)(handover.Batch,[]handover.Item,error){
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return handover.Batch{},nil,err}
	currentMission,err:=s.store.Mission(ctx,missionID)
	if err!=nil{return handover.Batch{},nil,err}
	if currentMission.Status!=mission.Launched&&currentMission.Status!=mission.Delivered{
		return handover.Batch{},nil,platform.Wrap(platform.ErrInvalidState,"handover.create","mission",missionID,"mission has not launched",nil)
	}
	now:=s.now().UTC()
	batch,err:=handover.NewBatch(missionID,partnerCode,len(commands),now)
	if err!=nil{return handover.Batch{},nil,err}
	batch.ID=store.NewID("hdb")
	items:=make([]handover.Item,0,len(commands))
	for _,command:=range commands{
		item,itemErr:=handover.NewItem(batch.ID,command.ExternalRef,command.Kind,command.Digest,now)
		if itemErr!=nil{return handover.Batch{},nil,itemErr}
		item.ID=store.NewID("hdi")
		items=append(items,item)
	}
	event,_:=audit.New(principal.UserID,requestID,"handover.batch.create","handover_batch",batch.ID,"success",map[string]any{"mission_id":missionID,"partner_code":batch.PartnerCode,"item_count":len(items)},now)
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		if err:=store.InsertHandoverBatch(ctx,tx,batch);err!=nil{return err}
		for _,item:=range items{if err:=store.InsertHandoverItem(ctx,tx,item);err!=nil{return err}}
		return store.InsertAudit(ctx,tx,event)
	})
	return batch,items,err
}

func (s *HandoverService) StartReview(ctx context.Context,principal Principal,requestID,batchID string)(handover.Batch,error){
	if err:=auth.Authorize(principal.Role,auth.Operator,auth.MissionController);err!=nil{return handover.Batch{},err}
	current,err:=s.store.HandoverBatch(ctx,batchID)
	if err!=nil{return handover.Batch{},err}
	items,err:=s.store.HandoverItems(ctx,batchID,"",500,0)
	if err!=nil{return handover.Batch{},err}
	next,err:=current.StartReview(len(items),s.now())
	if err!=nil{return handover.Batch{},err}
	event,_:=audit.New(principal.UserID,requestID,"handover.batch.review","handover_batch",batchID,"success",map[string]any{"item_count":len(items)},s.now())
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.UpdateHandoverBatch(ctx,tx,next,current.Version);err!=nil{return err};return store.InsertAudit(ctx,tx,event)})
	return next,err
}

func (s *HandoverService) DecideItem(ctx context.Context,principal Principal,requestID,itemID string,accepted bool,reason string)(handover.Batch,handover.Item,error){
	if err:=auth.Authorize(principal.Role,auth.MissionController);err!=nil{return handover.Batch{},handover.Item{},err}
	currentItem,err:=s.store.HandoverItem(ctx,itemID)
	if err!=nil{return handover.Batch{},handover.Item{},err}
	currentBatch,err:=s.store.HandoverBatch(ctx,currentItem.BatchID)
	if err!=nil{return handover.Batch{},handover.Item{},err}
	nextItem,err:=currentItem.Decide(accepted,reason,s.now())
	if err!=nil{return handover.Batch{},handover.Item{},err}
	nextBatch,err:=currentBatch.ApplyDecision(currentItem,nextItem)
	if err!=nil{return handover.Batch{},handover.Item{},err}
	event,_:=audit.New(principal.UserID,requestID,"handover.item.decide","handover_item",itemID,"success",map[string]any{"accepted":accepted,"batch_id":currentBatch.ID},s.now())
	if err:=s.store.CommitHandoverItemDecision(ctx,nextItem,currentItem.Version);err!=nil{return handover.Batch{},handover.Item{},err}
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{
		if err:=store.UpdateHandoverBatch(ctx,tx,nextBatch,currentBatch.Version);err!=nil{return err}
		return store.InsertAudit(ctx,tx,event)
	})
	return nextBatch,nextItem,err
}

func (s *HandoverService) Complete(ctx context.Context,principal Principal,requestID,batchID string)(handover.Batch,error){
	if err:=auth.Authorize(principal.Role,auth.MissionController);err!=nil{return handover.Batch{},err}
	current,err:=s.store.HandoverBatch(ctx,batchID)
	if err!=nil{return handover.Batch{},err}
	next,err:=current.Complete(s.now())
	if err!=nil{return handover.Batch{},err}
	event,_:=audit.New(principal.UserID,requestID,"handover.batch.complete","handover_batch",batchID,"success",map[string]any{"accepted":next.AcceptedItems,"rejected":next.RejectedItems},s.now())
	err=s.store.Transact(ctx,func(tx *sql.Tx)error{if err:=store.UpdateHandoverBatch(ctx,tx,next,current.Version);err!=nil{return err};return store.InsertAudit(ctx,tx,event)})
	return next,err
}
