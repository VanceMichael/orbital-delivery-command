package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type IdempotencyRecord struct { Scope,Key,RequestHash string; ResponseCode int; ResponseBody []byte; CreatedAt,ExpiresAt time.Time }

func (s *Store) ClaimIdempotency(ctx context.Context,q Querier,record IdempotencyRecord)error{_,err:=q.ExecContext(ctx,`INSERT INTO idempotency_keys(scope,key,request_hash,response_code,response_body,created_at,expires_at) VALUES(?,?,?,?,?,?,?)`,record.Scope,record.Key,record.RequestHash,nil,nil,formatTime(record.CreatedAt),formatTime(record.ExpiresAt));if err!=nil{return mapError("store.claim_idempotency","idempotency",record.Scope+":"+record.Key,err)};return nil}
func (s *Store) CompleteIdempotency(ctx context.Context,q Querier,scope,key string,code int,body []byte)error{result,err:=q.ExecContext(ctx,`UPDATE idempotency_keys SET response_code=?,response_body=? WHERE scope=? AND key=? AND response_code IS NULL`,code,body,scope,key);if err!=nil{return mapError("store.complete_idempotency","idempotency",scope+":"+key,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrConflict,"store.complete_idempotency","idempotency",scope+":"+key,"claim missing or completed",nil)};return nil}
func (s *Store) Idempotency(ctx context.Context,scope,key string)(IdempotencyRecord,error){var value IdempotencyRecord;var code sql.NullInt64;var created,expires string;err:=s.db.QueryRowContext(ctx,`SELECT scope,key,request_hash,response_code,response_body,created_at,expires_at FROM idempotency_keys WHERE scope=? AND key=?`,scope,key).Scan(&value.Scope,&value.Key,&value.RequestHash,&code,&value.ResponseBody,&created,&expires);if err!=nil{return IdempotencyRecord{},mapError("store.idempotency","idempotency",scope+":"+key,err)};if code.Valid{value.ResponseCode=int(code.Int64)};value.CreatedAt,_=parseTime(created);value.ExpiresAt,_=parseTime(expires);return value,nil}
func (s *Store) DeleteExpiredIdempotency(ctx context.Context,now time.Time)(int64,error){result,err:=s.db.ExecContext(ctx,`DELETE FROM idempotency_keys WHERE expires_at<=?`,formatTime(now));if err!=nil{return 0,mapError("store.delete_idempotency","idempotency","",err)};count,_:=result.RowsAffected();return count,nil}

func (s *Store) AuditEvents(ctx context.Context,filter audit.Filter)([]audit.Event,error){normalized,err:=filter.Normalize();if err!=nil{return nil,err};where:=[]string{"1=1"};args:=[]any{};if normalized.ActorID!=""{where=append(where,"actor_id=?");args=append(args,normalized.ActorID)};if normalized.ObjectType!=""{where=append(where,"object_type=?");args=append(args,normalized.ObjectType)};if normalized.ObjectID!=""{where=append(where,"object_id=?");args=append(args,normalized.ObjectID)};if normalized.Action!=""{where=append(where,"action=?");args=append(args,normalized.Action)};if normalized.From!=nil{where=append(where,"created_at>=?");args=append(args,formatTime(*normalized.From))};if normalized.To!=nil{where=append(where,"created_at<?");args=append(args,formatTime(*normalized.To))};args=append(args,normalized.Limit,normalized.Offset);rows,err:=s.db.QueryContext(ctx,`SELECT id,actor_id,request_id,action,object_type,object_id,result,details,created_at FROM audit_events WHERE `+strings.Join(where," AND ")+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`,args...);if err!=nil{return nil,mapError("store.audit_events","audit","",err)};defer rows.Close();values:=[]audit.Event{};for rows.Next(){var value audit.Event;var created string;if err:=rows.Scan(&value.ID,&value.ActorID,&value.RequestID,&value.Action,&value.ObjectType,&value.ObjectID,&value.Result,&value.Details,&created);err!=nil{return nil,err};value.CreatedAt,_=parseTime(created);values=append(values,value)};return audit.Clone(values),rows.Err()}
