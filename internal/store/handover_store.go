package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/handover"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func InsertHandoverBatch(ctx context.Context,q Querier,value handover.Batch)error{
	_,err:=q.ExecContext(ctx,`INSERT INTO handover_batches(id,mission_id,partner_code,status,expected_items,accepted_items,rejected_items,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.PartnerCode,value.Status,value.ExpectedItems,value.AcceptedItems,value.RejectedItems,value.Version,formatTime(value.CreatedAt),formatTime(value.UpdatedAt))
	if err!=nil{return mapError("store.insert_handover_batch","handover_batch",value.ID,err)}
	return nil
}

func InsertHandoverItem(ctx context.Context,q Querier,value handover.Item)error{
	_,err:=q.ExecContext(ctx,`INSERT INTO handover_items(id,batch_id,external_ref,kind,digest,status,rejection_reason,accepted_at,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,value.ID,value.BatchID,value.ExternalRef,value.Kind,value.Digest,value.Status,value.RejectionReason,nullableTime(value.AcceptedAt),value.Version,formatTime(value.CreatedAt),formatTime(value.UpdatedAt))
	if err!=nil{return mapError("store.insert_handover_item","handover_item",value.ID,err)}
	return nil
}

func (s *Store) HandoverBatch(ctx context.Context,id string)(handover.Batch,error){
	var value handover.Batch
	var created,updated string
	err:=s.db.QueryRowContext(ctx,`SELECT id,mission_id,partner_code,status,expected_items,accepted_items,rejected_items,version,created_at,updated_at FROM handover_batches WHERE id=?`,id).Scan(&value.ID,&value.MissionID,&value.PartnerCode,&value.Status,&value.ExpectedItems,&value.AcceptedItems,&value.RejectedItems,&value.Version,&created,&updated)
	if err!=nil{return handover.Batch{},mapError("store.handover_batch","handover_batch",id,err)}
	value.CreatedAt,err=parseTime(created)
	if err!=nil{return handover.Batch{},platform.Wrap(platform.ErrUnavailable,"store.handover_batch","handover_batch",id,"invalid creation time",err)}
	value.UpdatedAt,err=parseTime(updated)
	if err!=nil{return handover.Batch{},platform.Wrap(platform.ErrUnavailable,"store.handover_batch","handover_batch",id,"invalid update time",err)}
	return value,nil
}

func (s *Store) HandoverItem(ctx context.Context,id string)(handover.Item,error){
	var value handover.Item
	var accepted sql.NullString
	var created,updated string
	err:=s.db.QueryRowContext(ctx,`SELECT id,batch_id,external_ref,kind,digest,status,rejection_reason,accepted_at,version,created_at,updated_at FROM handover_items WHERE id=?`,id).Scan(&value.ID,&value.BatchID,&value.ExternalRef,&value.Kind,&value.Digest,&value.Status,&value.RejectionReason,&accepted,&value.Version,&created,&updated)
	if err!=nil{return handover.Item{},mapError("store.handover_item","handover_item",id,err)}
	value.AcceptedAt,err=parseNullable(accepted)
	if err!=nil{return handover.Item{},err}
	value.CreatedAt,err=parseTime(created)
	if err!=nil{return handover.Item{},err}
	value.UpdatedAt,err=parseTime(updated)
	if err!=nil{return handover.Item{},err}
	return value,nil
}

func (s *Store) HandoverItems(ctx context.Context,batchID,status string,limit,offset int)([]handover.Item,error){
	if limit==0{limit=50}
	if limit<1||limit>200||offset<0{return nil,platform.Wrap(platform.ErrInvalid,"store.handover_items","handover_batch",batchID,"invalid pagination",nil)}
	query:=`SELECT id,batch_id,external_ref,kind,digest,status,rejection_reason,accepted_at,version,created_at,updated_at FROM handover_items WHERE batch_id=?`
	args:=[]any{batchID}
	if status!=""{query+=` AND status=?`;args=append(args,status)}
	query+=` ORDER BY external_ref,id LIMIT ? OFFSET ?`
	args=append(args,limit,offset)
	rows,err:=s.db.QueryContext(ctx,query,args...)
	if err!=nil{return nil,mapError("store.handover_items","handover_batch",batchID,err)}
	defer rows.Close()
	values:=[]handover.Item{}
	for rows.Next(){
		var value handover.Item
		var accepted sql.NullString
		var created,updated string
		if err:=rows.Scan(&value.ID,&value.BatchID,&value.ExternalRef,&value.Kind,&value.Digest,&value.Status,&value.RejectionReason,&accepted,&value.Version,&created,&updated);err!=nil{return nil,err}
		value.AcceptedAt,_=parseNullable(accepted)
		value.CreatedAt,_=parseTime(created)
		value.UpdatedAt,_=parseTime(updated)
		values=append(values,value)
	}
	return values,rows.Err()
}

func UpdateHandoverBatch(ctx context.Context,q Querier,value handover.Batch,expectedVersion int64)error{
	result,err:=q.ExecContext(ctx,`UPDATE handover_batches SET status=?,accepted_items=?,rejected_items=?,version=?,updated_at=? WHERE id=? AND version=?`,value.Status,value.AcceptedItems,value.RejectedItems,value.Version,formatTime(value.UpdatedAt),value.ID,expectedVersion)
	if err!=nil{return mapError("store.update_handover_batch","handover_batch",value.ID,err)}
	count,_:=result.RowsAffected()
	if count==0{return platform.Wrap(platform.ErrVersion,"store.update_handover_batch","handover_batch",value.ID,"batch changed concurrently",nil)}
	return nil
}

func UpdateHandoverItem(ctx context.Context,q Querier,value handover.Item,expectedVersion int64)error{
	result,err:=q.ExecContext(ctx,`UPDATE handover_items SET status=?,rejection_reason=?,accepted_at=?,version=?,updated_at=? WHERE id=? AND version=?`,value.Status,value.RejectionReason,nullableTime(value.AcceptedAt),value.Version,formatTime(value.UpdatedAt),value.ID,expectedVersion)
	if err!=nil{return mapError("store.update_handover_item","handover_item",value.ID,err)}
	count,_:=result.RowsAffected()
	if count==0{return platform.Wrap(platform.ErrVersion,"store.update_handover_item","handover_item",value.ID,"item changed concurrently",nil)}
	return nil
}

func (s *Store) CommitHandoverItemDecision(ctx context.Context,value handover.Item,expectedVersion int64)error{
	result,err:=s.db.ExecContext(ctx,`UPDATE handover_items SET status=?,rejection_reason=?,accepted_at=?,version=?,updated_at=? WHERE id=? AND version=?`,value.Status,value.RejectionReason,nullableTime(value.AcceptedAt),value.Version,formatTime(value.UpdatedAt),value.ID,expectedVersion)
	if err!=nil{return mapError("store.commit_handover_item_decision","handover_item",value.ID,err)}
	count,_:=result.RowsAffected()
	if count==0{return platform.Wrap(platform.ErrVersion,"store.commit_handover_item_decision","handover_item",value.ID,"item changed concurrently",nil)}
	return nil
}

func (s *Store) DeleteOldCancelledHandovers(ctx context.Context,before time.Time)(int64,error){
	result,err:=s.db.ExecContext(ctx,`DELETE FROM handover_batches WHERE status='cancelled' AND updated_at<?`,formatTime(before))
	if err!=nil{return 0,mapError("store.delete_handovers","handover_batch","",err)}
	count,_:=result.RowsAffected()
	return count,nil
}
