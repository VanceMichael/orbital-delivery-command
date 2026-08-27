package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/service"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type testAPI struct {
	handler http.Handler
	store *store.Store
	sessions *service.SessionService
}

func newTestAPI(t *testing.T)testAPI{
	t.Helper()
	database,err:=store.Open(context.Background(),filepath.Join(t.TempDir(),"http.db"))
	if err!=nil{t.Fatal(err)}
	t.Cleanup(func(){database.Close()})
	if err:=database.SeedCatalog(context.Background(),time.Now());err!=nil{t.Fatal(err)}
	sessions:=service.NewSessionService(database,time.Hour,"http-test-salt")
	if err:=sessions.Bootstrap(context.Background(),"operator","long-test-password");err!=nil{t.Fatal(err)}
	logger:=slog.New(slog.NewTextHandler(io.Discard,nil))
	server:=New(database,sessions,service.NewMissionService(database),service.NewResourceService(database),service.NewDeliveryService(database),service.NewOperationsService(database),logger)
	return testAPI{handler:server.Handler(),store:database,sessions:sessions}
}

func perform(t *testing.T,handler http.Handler,method,path,body,token string)*httptest.ResponseRecorder{
	t.Helper()
	req:=httptest.NewRequest(method,path,strings.NewReader(body))
	req.Header.Set("Content-Type","application/json")
	if token!=""{req.Header.Set("Authorization","Bearer "+token)}
	recorder:=httptest.NewRecorder()
	handler.ServeHTTP(recorder,req)
	return recorder
}

func TestHealthAndReadyContracts(t *testing.T){
	api:=newTestAPI(t)
	for _,path:=range []string{"/healthz","/readyz"}{
		recorder:=perform(t,api.handler,http.MethodGet,path,"","")
		if recorder.Code!=http.StatusOK{t.Fatalf("%s status=%d body=%s",path,recorder.Code,recorder.Body.String())}
		if recorder.Header().Get("Content-Type")!="application/json"{t.Fatalf("%s content type=%q",path,recorder.Header().Get("Content-Type"))}
		if recorder.Header().Get("X-Request-ID")==""{t.Fatalf("%s missing request ID",path)}
	}
}

func TestLoginLogoutAndRevocationContract(t *testing.T){
	api:=newTestAPI(t)
	bad:=perform(t,api.handler,http.MethodPost,"/v1/sessions",`{"username":"operator","password":"wrong"}`,"")
	if bad.Code!=http.StatusUnauthorized{t.Fatalf("bad login status=%d body=%s",bad.Code,bad.Body.String())}
	good:=perform(t,api.handler,http.MethodPost,"/v1/sessions",`{"username":"operator","password":"long-test-password"}`,"")
	if good.Code!=http.StatusCreated{t.Fatalf("login status=%d body=%s",good.Code,good.Body.String())}
	var payload struct{Data struct{Token string `json:"token"`;Role string `json:"role"`} `json:"data"`}
	if err:=json.Unmarshal(good.Body.Bytes(),&payload);err!=nil{t.Fatal(err)}
	if payload.Data.Token==""||payload.Data.Role!="operator"{t.Fatalf("payload=%+v",payload)}
	logout:=perform(t,api.handler,http.MethodDelete,"/v1/sessions/current","",payload.Data.Token)
	if logout.Code!=http.StatusNoContent{t.Fatalf("logout=%d body=%s",logout.Code,logout.Body.String())}
	reuse:=perform(t,api.handler,http.MethodGet,"/v1/missions/missing","",payload.Data.Token)
	if reuse.Code!=http.StatusUnauthorized{t.Fatalf("reuse=%d body=%s",reuse.Code,reuse.Body.String())}
}

func TestProtectedEndpointRequiresValidBearer(t *testing.T){
	api:=newTestAPI(t)
	tests:=[]struct{name,header string}{{"missing",""},{"wrong scheme","Basic abc"},{"blank bearer","Bearer "},{"unknown token","Bearer unknown"}}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			req:=httptest.NewRequest(http.MethodGet,"/v1/missions/missing",nil)
			if test.header!=""{req.Header.Set("Authorization",test.header)}
			recorder:=httptest.NewRecorder()
			api.handler.ServeHTTP(recorder,req)
			if recorder.Code!=http.StatusUnauthorized{t.Fatalf("status=%d body=%s",recorder.Code,recorder.Body.String())}
			var body envelope
			if err:=json.Unmarshal(recorder.Body.Bytes(),&body);err!=nil{t.Fatal(err)}
			if body.Error==nil||body.Error.Code!="unauthorized"||body.Error.RequestID==""{t.Fatalf("error=%+v",body.Error)}
		})
	}
}

func TestCreateReadAndActivateMission(t *testing.T){
	api:=newTestAPI(t)
	token,_,err:=api.sessions.Login(context.Background(),"operator","long-test-password")
	if err!=nil{t.Fatal(err)}
	created:=perform(t,api.handler,http.MethodPost,"/v1/missions",`{"CustomerID":"cus_demo_id","Name":"SEA export mission","DestinationCountry":"SG"}`,token)
	if created.Code!=http.StatusCreated{t.Fatalf("create=%d body=%s",created.Code,created.Body.String())}
	var body struct{Data struct{ID string `json:"ID"`;Status string `json:"Status"`} `json:"data"`}
	if err:=json.Unmarshal(created.Body.Bytes(),&body);err!=nil{t.Fatal(err)}
	if body.Data.ID==""||body.Data.Status!="draft"{t.Fatalf("create body=%+v",body)}
	read:=perform(t,api.handler,http.MethodGet,"/v1/missions/"+body.Data.ID,"",token)
	if read.Code!=http.StatusOK{t.Fatalf("read=%d body=%s",read.Code,read.Body.String())}
	activated:=perform(t,api.handler,http.MethodPost,"/v1/missions/"+body.Data.ID+"/activate",`{}`,token)
	if activated.Code!=http.StatusOK{t.Fatalf("activate=%d body=%s",activated.Code,activated.Body.String())}
	again:=perform(t,api.handler,http.MethodPost,"/v1/missions/"+body.Data.ID+"/activate",`{}`,token)
	if again.Code!=http.StatusConflict{t.Fatalf("second activation=%d body=%s",again.Code,again.Body.String())}
}

func TestJSONFailuresUseStableErrorEnvelope(t *testing.T){
	api:=newTestAPI(t)
	token,_,_:=api.sessions.Login(context.Background(),"operator","long-test-password")
	tests:=[]struct{name,body string}{{"malformed",`{"CustomerID":`},{"unknown field",`{"Unknown":true}`},{"multiple values",`{} {}`},{"empty",``}}
	for _,test:=range tests{
		t.Run(test.name,func(t *testing.T){
			recorder:=perform(t,api.handler,http.MethodPost,"/v1/missions",test.body,token)
			if recorder.Code!=http.StatusBadRequest{t.Fatalf("status=%d body=%s",recorder.Code,recorder.Body.String())}
			var value envelope
			if err:=json.Unmarshal(recorder.Body.Bytes(),&value);err!=nil{t.Fatal(err)}
			if value.Error==nil||value.Error.Code!="invalid_input"||value.Error.RequestID==""{t.Fatalf("value=%+v",value)}
		})
	}
}

func TestCustomRequestIDIsPreserved(t *testing.T){
	api:=newTestAPI(t)
	req:=httptest.NewRequest(http.MethodGet,"/healthz",bytes.NewReader(nil))
	req.Header.Set("X-Request-ID","partner-request-123")
	recorder:=httptest.NewRecorder()
	api.handler.ServeHTTP(recorder,req)
	if recorder.Header().Get("X-Request-ID")!="partner-request-123"{t.Fatalf("request ID=%q",recorder.Header().Get("X-Request-ID"))}
}

func TestMissingMissionReturnsNotFoundEnvelope(t *testing.T) {
	api := newTestAPI(t)
	token, _, err := api.sessions.Login(context.Background(), "operator", "long-test-password")
	if err != nil {
		t.Fatal(err)
	}
	recorder := perform(t, api.handler, http.MethodGet, "/v1/missions/does-not-exist", "", token)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var value envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if value.Error == nil || value.Error.Code != "not_found" || value.Error.RequestID == "" {
		t.Fatalf("error=%+v", value.Error)
	}
}
