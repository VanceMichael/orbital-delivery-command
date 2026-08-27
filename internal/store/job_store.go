package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func (s *Store) InsertJob(ctx context.Context,q Querier,value jobs.Job)error{_,err:=q.ExecContext(ctx,`INSERT INTO jobs(id,kind,object_id,payload,status,attempts,max_attempts,available_at,lease_owner,lease_until,last_error,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,value.ID,value.Kind,value.ObjectID,[]byte(value.Payload),value.Status,value.Attempts,value.MaxAttempts,formatTime(value.AvailableAt),value.LeaseOwner,nullableTime(value.LeaseUntil),value.LastError,formatTime(value.CreatedAt),formatTime(value.UpdatedAt));if err!=nil{return mapError("store.insert_job","job",value.ID,err)};return nil}

func scanJob(scanner interface{Scan(...any)error})(jobs.Job,error){var value jobs.Job;var available,created,updated string;var lease sql.NullString;err:=scanner.Scan(&value.ID,&value.Kind,&value.ObjectID,&value.Payload,&value.Status,&value.Attempts,&value.MaxAttempts,&available,&value.LeaseOwner,&lease,&value.LastError,&created,&updated);if err!=nil{return jobs.Job{},err};value.AvailableAt,_=parseTime(available);value.LeaseUntil,_=parseNullable(lease);value.CreatedAt,_=parseTime(created);value.UpdatedAt,_=parseTime(updated);return value,nil}

func (s *Store) LeaseNextJob(ctx context.Context,owner string,duration time.Duration,now time.Time)(jobs.Job,error){var leased jobs.Job;err:=s.Transact(ctx,func(tx *sql.Tx)error{row:=tx.QueryRowContext(ctx,`SELECT id,kind,object_id,payload,status,attempts,max_attempts,available_at,lease_owner,lease_until,last_error,created_at,updated_at FROM jobs WHERE status IN ('queued','retry_wait') AND available_at<=? AND (lease_until IS NULL OR lease_until<=?) ORDER BY available_at,id LIMIT 1`,formatTime(now),formatTime(now));current,err:=scanJob(row);if err!=nil{if errors.Is(err,sql.ErrNoRows){return platform.Wrap(platform.ErrNotFound,"store.lease_job","job","","no available job",err)};return mapError("store.lease_job","job","",err)};leased,err=current.Lease(owner,duration,now);if err!=nil{return err};result,err:=tx.ExecContext(ctx,`UPDATE jobs SET status=?,attempts=?,lease_owner=?,lease_until=?,updated_at=? WHERE id=? AND status=? AND attempts=?`,leased.Status,leased.Attempts,leased.LeaseOwner,nullableTime(leased.LeaseUntil),formatTime(leased.UpdatedAt),leased.ID,current.Status,current.Attempts);if err!=nil{return mapError("store.lease_job","job",current.ID,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrConflict,"store.lease_job","job",current.ID,"job leased concurrently",nil)};return nil});return leased,err}

func (s *Store) SaveJobOutcome(ctx context.Context,value jobs.Job,owner string)error{result,err:=s.db.ExecContext(ctx,`UPDATE jobs SET status=?,attempts=?,available_at=?,lease_owner=?,lease_until=?,last_error=?,updated_at=? WHERE id=? AND status='running' AND lease_owner=?`,value.Status,value.Attempts,formatTime(value.AvailableAt),value.LeaseOwner,nullableTime(value.LeaseUntil),value.LastError,formatTime(value.UpdatedAt),value.ID,owner);if err!=nil{return mapError("store.save_job","job",value.ID,err)};count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrConflict,"store.save_job","job",value.ID,"lease ownership changed",nil)};return nil}

func (s *Store) RecoverExpiredJobs(ctx context.Context,now time.Time)(int64,error){result,err:=s.db.ExecContext(ctx,`UPDATE jobs SET status=CASE WHEN attempts>=max_attempts THEN 'failed' ELSE 'retry_wait' END, available_at=?,lease_owner='',lease_until=NULL,last_error=CASE WHEN last_error='' THEN 'worker lease expired' ELSE last_error END,updated_at=? WHERE status='running' AND lease_until<=?`,formatTime(now),formatTime(now),formatTime(now));if err!=nil{return 0,mapError("store.recover_jobs","job","",err)};count,_:=result.RowsAffected();return count,nil}

func (s *Store) CancelJobsForObject(ctx context.Context,q Querier,objectID string,now time.Time)(int64,error){result,err:=q.ExecContext(ctx,`UPDATE jobs SET status='cancelled',lease_owner='',lease_until=NULL,updated_at=? WHERE object_id=? AND status IN ('queued','retry_wait')`,formatTime(now),objectID);if err!=nil{return 0,mapError("store.cancel_jobs","job",objectID,err)};count,_:=result.RowsAffected();return count,nil}

func (s *Store) Job(ctx context.Context,id string)(jobs.Job,error){value,err:=scanJob(s.db.QueryRowContext(ctx,`SELECT id,kind,object_id,payload,status,attempts,max_attempts,available_at,lease_owner,lease_until,last_error,created_at,updated_at FROM jobs WHERE id=?`,id));if err!=nil{return jobs.Job{},mapError("store.job","job",id,err)};return value,nil}
