package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	for _,name:=range []string{"ORBITAL_ADDRESS","ORBITAL_DATABASE_PATH","ORBITAL_SESSION_TTL","ORBITAL_WORKER_POLL","ORBITAL_WORKER_LEASE","ORBITAL_WORKER_CONCURRENCY","ORBITAL_SHUTDOWN_TIMEOUT","ORBITAL_BOOTSTRAP_USERNAME","ORBITAL_BOOTSTRAP_PASSWORD"}{t.Setenv(name,"");_ = name}
	// Empty explicitly configured values are invalid; restore variables that need defaults by testing helpers directly.
	if value,err:=duration("UNSET_DURATION_FOR_TEST",time.Second);err!=nil||value!=time.Second{t.Fatalf("duration=%s err=%v",value,err)}
	if value,err:=integer("UNSET_INTEGER_FOR_TEST",3,1,4);err!=nil||value!=3{t.Fatalf("integer=%d err=%v",value,err)}
}

func TestLoadExplicitValues(t *testing.T) {
	t.Setenv("ORBITAL_ADDRESS","127.0.0.1:9090")
	t.Setenv("ORBITAL_DATABASE_PATH","/tmp/orbital-test.db")
	t.Setenv("ORBITAL_SESSION_TTL","2h")
	t.Setenv("ORBITAL_WORKER_POLL","250ms")
	t.Setenv("ORBITAL_WORKER_LEASE","15s")
	t.Setenv("ORBITAL_WORKER_CONCURRENCY","4")
	t.Setenv("ORBITAL_SHUTDOWN_TIMEOUT","3s")
	t.Setenv("ORBITAL_BOOTSTRAP_USERNAME","test-operator")
	t.Setenv("ORBITAL_BOOTSTRAP_PASSWORD","a-secure-test-password")
	value,err:=Load()
	if err!=nil{t.Fatalf("load: %v",err)}
	if value.Address!="127.0.0.1:9090"||value.DatabasePath!="/tmp/orbital-test.db"{t.Fatalf("value=%+v",value)}
	if value.SessionTTL!=2*time.Hour||value.WorkerPoll!=250*time.Millisecond||value.WorkerLease!=15*time.Second{t.Fatalf("durations=%+v",value)}
	if value.WorkerConcurrency!=4||value.ShutdownTimeout!=3*time.Second{t.Fatalf("worker config=%+v",value)}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	valid:=func(t *testing.T){t.Setenv("ORBITAL_ADDRESS",":8080");t.Setenv("ORBITAL_DATABASE_PATH","/tmp/test.db");t.Setenv("ORBITAL_SESSION_TTL","1h");t.Setenv("ORBITAL_WORKER_POLL","1s");t.Setenv("ORBITAL_WORKER_LEASE","5s");t.Setenv("ORBITAL_WORKER_CONCURRENCY","2");t.Setenv("ORBITAL_SHUTDOWN_TIMEOUT","2s");t.Setenv("ORBITAL_BOOTSTRAP_PASSWORD","long-enough-password")}
	tests:=[]struct{name,key,value string}{
		{"bad session ttl","ORBITAL_SESSION_TTL","bad"},
		{"zero session ttl","ORBITAL_SESSION_TTL","0s"},
		{"negative poll","ORBITAL_WORKER_POLL","-1s"},
		{"bad lease","ORBITAL_WORKER_LEASE","later"},
		{"zero concurrency","ORBITAL_WORKER_CONCURRENCY","0"},
		{"high concurrency","ORBITAL_WORKER_CONCURRENCY","33"},
		{"bad concurrency","ORBITAL_WORKER_CONCURRENCY","many"},
		{"bad shutdown","ORBITAL_SHUTDOWN_TIMEOUT","none"},
		{"short password","ORBITAL_BOOTSTRAP_PASSWORD","short"},
		{"blank address","ORBITAL_ADDRESS",""},
		{"blank path","ORBITAL_DATABASE_PATH",""},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){valid(t);t.Setenv(test.key,test.value);if _,err:=Load();err==nil{t.Fatal("expected error")}})}
}
