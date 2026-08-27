package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type Handler func(context.Context,jobs.Job)error

type Pool struct {
	store *store.Store
	logger *slog.Logger
	owner string
	concurrency int
	poll time.Duration
	lease time.Duration
	backoff time.Duration
	handlers map[string]Handler
	wg sync.WaitGroup
}

func New(database *store.Store,logger *slog.Logger,owner string,concurrency int,poll,lease time.Duration)*Pool{
	return &Pool{store:database,logger:logger,owner:owner,concurrency:concurrency,poll:poll,lease:lease,backoff:time.Second,handlers:map[string]Handler{}}
}

func (p *Pool) Register(kind string,handler Handler)error{
	if kind==""||handler==nil{return platform.Wrap(platform.ErrInvalid,"worker.register","handler",kind,"kind and handler required",nil)}
	if _,exists:=p.handlers[kind];exists{return platform.Wrap(platform.ErrConflict,"worker.register","handler",kind,"handler already registered",nil)}
	p.handlers[kind]=handler
	return nil
}

func (p *Pool) Start(ctx context.Context){
	for index:=0;index<p.concurrency;index++{
		p.wg.Add(1)
		go p.loop(ctx,fmt.Sprintf("%s-%d",p.owner,index+1))
	}
}

func (p *Pool) Wait(){p.wg.Wait()}

func (p *Pool) loop(ctx context.Context,owner string){
	defer p.wg.Done()
	ticker:=time.NewTicker(p.poll)
	defer ticker.Stop()
	for{
		select{
		case <-ctx.Done():return
		case <-ticker.C:
			if _,err:=p.store.RecoverExpiredJobs(ctx,time.Now().UTC());err!=nil&&!errors.Is(err,context.Canceled){p.logger.Error("recover expired jobs","error",err)}
			p.runOne(ctx,owner)
		}
	}
}

func (p *Pool) runOne(ctx context.Context,owner string){
	job,err:=p.store.LeaseNextJob(ctx,owner,p.lease,time.Now().UTC())
	if err!=nil{
		if !errors.Is(err,platform.ErrNotFound)&&!errors.Is(err,context.Canceled){p.logger.Warn("lease job","owner",owner,"error",err)}
		return
	}
	handler,ok:=p.handlers[job.Kind]
	if !ok{err=fmt.Errorf("no handler for job kind %s",job.Kind)}else{jobCtx,cancel:=context.WithTimeout(ctx,p.lease);err=handler(jobCtx,job);cancel()}
	now:=time.Now().UTC()
	if err==nil{
		completed,transitionErr:=job.Succeed(owner,now)
		if transitionErr==nil{transitionErr=p.store.SaveJobOutcome(ctx,completed,owner)}
		if transitionErr!=nil{p.logger.Error("complete job","job_id",job.ID,"error",transitionErr)}
		return
	}
	failed,transitionErr:=job.Fail(owner,err,p.backoff,now)
	if transitionErr==nil{transitionErr=p.store.SaveJobOutcome(ctx,failed,owner)}
	if transitionErr!=nil{p.logger.Error("fail job","job_id",job.ID,"error",transitionErr);return}
	p.logger.Warn("job execution failed","job_id",job.ID,"kind",job.Kind,"attempt",failed.Attempts,"status",failed.Status,"error",err)
}
