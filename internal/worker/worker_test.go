package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

func workerStore(t *testing.T)*store.Store{t.Helper();value,err:=store.Open(context.Background(),filepath.Join(t.TempDir(),"worker.db"));if err!=nil{t.Fatal(err)};t.Cleanup(func(){value.Close()});return value}

func TestRegisterRejectsInvalidAndDuplicateHandlers(t *testing.T){
	pool:=New(workerStore(t),slog.New(slog.NewTextHandler(io.Discard,nil)),"owner",1,time.Millisecond,time.Second)
	if err:=pool.Register("",func(context.Context,jobs.Job)error{return nil});!errors.Is(err,platform.ErrInvalid){t.Fatalf("blank kind=%v",err)}
	if err:=pool.Register("kind",nil);!errors.Is(err,platform.ErrInvalid){t.Fatalf("nil handler=%v",err)}
	if err:=pool.Register("kind",func(context.Context,jobs.Job)error{return nil});err!=nil{t.Fatalf("register=%v",err)}
	if err:=pool.Register("kind",func(context.Context,jobs.Job)error{return nil});!errors.Is(err,platform.ErrConflict){t.Fatalf("duplicate=%v",err)}
}

func TestPoolProcessesPersistentJob(t *testing.T){
	database:=workerStore(t)
	now:=time.Now().UTC()
	job,_:=jobs.New("notify","mission",map[string]string{"status":"approved"},3,now)
	job.ID="job"
	if err:=database.InsertJob(context.Background(),database.DB(),job);err!=nil{t.Fatal(err)}
	pool:=New(database,slog.New(slog.NewTextHandler(io.Discard,nil)),"owner",1,time.Millisecond,time.Second)
	var calls atomic.Int64
	if err:=pool.Register("notify",func(context.Context,jobs.Job)error{calls.Add(1);return nil});err!=nil{t.Fatal(err)}
	ctx,cancel:=context.WithTimeout(context.Background(),250*time.Millisecond)
	defer cancel()
	pool.Start(ctx)
	deadline:=time.Now().Add(200*time.Millisecond)
	for time.Now().Before(deadline){stored,err:=database.Job(context.Background(),job.ID);if err==nil&&stored.Status==jobs.Succeeded{cancel();pool.Wait();if calls.Load()!=1{t.Fatalf("calls=%d",calls.Load())};return};time.Sleep(5*time.Millisecond)}
	cancel();pool.Wait();stored,_:=database.Job(context.Background(),job.ID);t.Fatalf("job status=%s calls=%d",stored.Status,calls.Load())
}

func TestPoolRetriesThenPermanentlyFails(t *testing.T){
	database:=workerStore(t)
	now:=time.Now().UTC()
	job,_:=jobs.New("always_fail","mission",nil,2,now)
	job.ID="job"
	if err:=database.InsertJob(context.Background(),database.DB(),job);err!=nil{t.Fatal(err)}
	pool:=New(database,slog.New(slog.NewTextHandler(io.Discard,nil)),"owner",1,time.Millisecond,50*time.Millisecond)
	pool.backoff=time.Millisecond
	if err:=pool.Register("always_fail",func(context.Context,jobs.Job)error{return errors.New("partner unavailable")});err!=nil{t.Fatal(err)}
	ctx,cancel:=context.WithTimeout(context.Background(),300*time.Millisecond)
	defer cancel();pool.Start(ctx)
	deadline:=time.Now().Add(250*time.Millisecond)
	for time.Now().Before(deadline){stored,err:=database.Job(context.Background(),job.ID);if err==nil&&stored.Status==jobs.Failed{cancel();pool.Wait();if stored.Attempts!=2{t.Fatalf("attempts=%d",stored.Attempts)};if stored.LastError!="partner unavailable"{t.Fatalf("last_error=%q",stored.LastError)};return};time.Sleep(5*time.Millisecond)}
	cancel();pool.Wait();stored,_:=database.Job(context.Background(),job.ID);t.Fatalf("job status=%s attempts=%d",stored.Status,stored.Attempts)
}

func TestPoolHonorsCancellation(t *testing.T){
	database:=workerStore(t)
	pool:=New(database,slog.New(slog.NewTextHandler(io.Discard,nil)),"owner",2,time.Millisecond,time.Second)
	ctx,cancel:=context.WithCancel(context.Background())
	pool.Start(ctx)
	cancel()
	done:=make(chan struct{})
	go func(){pool.Wait();close(done)}()
	select{case <-done:case <-time.After(time.Second):t.Fatal("pool did not stop after cancellation")}
}
