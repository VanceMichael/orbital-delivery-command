package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/handover"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func seedHandoverMission(t *testing.T,s *Store)mission.Mission{
	t.Helper()
	seedCustomer(t,s,"handover-customer")
	now:=time.Now().UTC()
	value:=sampleMission("handover-mission","handover-customer",now)
	value.Status=mission.Launched
	if err:=InsertMission(context.Background(),s.DB(),value);err!=nil{t.Fatalf("insert mission: %v",err)}
	return value
}

func sampleHandover(t *testing.T,s *Store)(handover.Batch,[]handover.Item){
	t.Helper()
	missionValue:=seedHandoverMission(t,s)
	now:=time.Now().UTC()
	batch,err:=handover.NewBatch(missionValue.ID,"SEA-PARTNER",2,now)
	if err!=nil{t.Fatal(err)}
	batch.ID="batch-1"
	digest:=strings.Repeat("a",64)
	first,_:=handover.NewItem(batch.ID,"external-a","telemetry",digest,now)
	first.ID="item-a"
	second,_:=handover.NewItem(batch.ID,"external-b","certificate",digest,now)
	second.ID="item-b"
	return batch,[]handover.Item{first,second}
}

func TestHandoverRoundTripAndOrderedQuery(t *testing.T){
	s:=openTestStore(t)
	ctx:=context.Background()
	batch,items:=sampleHandover(t,s)
	if err:=s.Transact(ctx,func(tx *sql.Tx)error{
		if err:=InsertHandoverBatch(ctx,tx,batch);err!=nil{return err}
		for index:=len(items)-1;index>=0;index--{if err:=InsertHandoverItem(ctx,tx,items[index]);err!=nil{return err}}
		return nil
	});err!=nil{t.Fatalf("insert handover: %v",err)}
	loadedBatch,err:=s.HandoverBatch(ctx,batch.ID)
	if err!=nil{t.Fatalf("load batch: %v",err)}
	if loadedBatch.MissionID!=batch.MissionID||loadedBatch.Status!=handover.BatchOpen||loadedBatch.ExpectedItems!=2{t.Fatalf("batch=%+v",loadedBatch)}
	loadedItem,err:=s.HandoverItem(ctx,items[0].ID)
	if err!=nil{t.Fatalf("load item: %v",err)}
	if loadedItem.ExternalRef!="external-a"||loadedItem.Status!=handover.ItemPending{t.Fatalf("item=%+v",loadedItem)}
	listed,err:=s.HandoverItems(ctx,batch.ID,"",10,0)
	if err!=nil{t.Fatalf("list: %v",err)}
	if len(listed)!=2||listed[0].ExternalRef!="external-a"||listed[1].ExternalRef!="external-b"{t.Fatalf("listed=%+v",listed)}
}

func TestHandoverTransactionRollsBackDuplicateItems(t *testing.T){
	s:=openTestStore(t)
	ctx:=context.Background()
	batch,items:=sampleHandover(t,s)
	items[1].ExternalRef=items[0].ExternalRef
	err:=s.Transact(ctx,func(tx *sql.Tx)error{
		if err:=InsertHandoverBatch(ctx,tx,batch);err!=nil{return err}
		for _,item:=range items{if err:=InsertHandoverItem(ctx,tx,item);err!=nil{return err}}
		return nil
	})
	if !errors.Is(err,platform.ErrConflict){t.Fatalf("expected duplicate conflict, got %v",err)}
	if _,err:=s.HandoverBatch(ctx,batch.ID);!errors.Is(err,platform.ErrNotFound){t.Fatalf("batch was not rolled back: %v",err)}
	if _,err:=s.HandoverItem(ctx,items[0].ID);!errors.Is(err,platform.ErrNotFound){t.Fatalf("item was not rolled back: %v",err)}
}

func TestHandoverOptimisticUpdates(t *testing.T){
	s:=openTestStore(t)
	ctx:=context.Background()
	batch,items:=sampleHandover(t,s)
	if err:=s.Transact(ctx,func(tx *sql.Tx)error{if err:=InsertHandoverBatch(ctx,tx,batch);err!=nil{return err};for _,item:=range items{if err:=InsertHandoverItem(ctx,tx,item);err!=nil{return err}};return nil});err!=nil{t.Fatal(err)}
	now:=time.Now()
	reviewing,err:=batch.StartReview(2,now)
	if err!=nil{t.Fatal(err)}
	if err:=UpdateHandoverBatch(ctx,s.DB(),reviewing,batch.Version);err!=nil{t.Fatalf("update batch: %v",err)}
	if err:=UpdateHandoverBatch(ctx,s.DB(),reviewing,batch.Version);!errors.Is(err,platform.ErrVersion){t.Fatalf("stale batch update=%v",err)}
	accepted,err:=items[0].Decide(true,"",now)
	if err!=nil{t.Fatal(err)}
	if err:=UpdateHandoverItem(ctx,s.DB(),accepted,items[0].Version);err!=nil{t.Fatalf("update item: %v",err)}
	if err:=UpdateHandoverItem(ctx,s.DB(),accepted,items[0].Version);!errors.Is(err,platform.ErrVersion){t.Fatalf("stale item update=%v",err)}
}

func TestHandoverFilteringAndPagination(t *testing.T){
	s:=openTestStore(t)
	ctx:=context.Background()
	batch,items:=sampleHandover(t,s)
	if err:=s.Transact(ctx,func(tx *sql.Tx)error{if err:=InsertHandoverBatch(ctx,tx,batch);err!=nil{return err};for _,item:=range items{if err:=InsertHandoverItem(ctx,tx,item);err!=nil{return err}};return nil});err!=nil{t.Fatal(err)}
	accepted,_:=items[0].Decide(true,"",time.Now())
	if err:=UpdateHandoverItem(ctx,s.DB(),accepted,items[0].Version);err!=nil{t.Fatal(err)}
	filtered,err:=s.HandoverItems(ctx,batch.ID,string(handover.ItemAccepted),10,0)
	if err!=nil{t.Fatal(err)}
	if len(filtered)!=1||filtered[0].ID!=items[0].ID{t.Fatalf("filtered=%+v",filtered)}
	page,err:=s.HandoverItems(ctx,batch.ID,"",1,1)
	if err!=nil{t.Fatal(err)}
	if len(page)!=1||page[0].ExternalRef!="external-b"{t.Fatalf("page=%+v",page)}
	for _,input:=range []struct{limit,offset int}{{-1,0},{201,0},{10,-1}}{if _,err:=s.HandoverItems(ctx,batch.ID,"",input.limit,input.offset);!errors.Is(err,platform.ErrInvalid){t.Fatalf("pagination %+v error=%v",input,err)}}
}
