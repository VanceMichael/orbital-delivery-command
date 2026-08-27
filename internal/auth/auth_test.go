package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func TestPasswordHashAndVerification(t *testing.T) {
	hash:=HashPassword("correct horse battery staple","salt")
	if len(hash)!=64{t.Fatalf("hash length=%d",len(hash))}
	if !VerifyPassword(hash,"correct horse battery staple","salt"){t.Fatal("correct password rejected")}
	if VerifyPassword(hash,"wrong password","salt"){t.Fatal("wrong password accepted")}
	if VerifyPassword(hash,"correct horse battery staple","other salt"){t.Fatal("wrong salt accepted")}
	if hash==HashPassword("correct horse battery staple","other salt"){t.Fatal("salt did not affect hash")}
	if hash!=HashPassword("correct horse battery staple","salt"){t.Fatal("hash not deterministic")}
}

func TestTokenGenerationAndDigest(t *testing.T) {
	one,digestOne,err:=NewToken()
	if err!=nil{t.Fatalf("new token: %v",err)}
	two,digestTwo,err:=NewToken()
	if err!=nil{t.Fatalf("new second token: %v",err)}
	if one==two{t.Fatal("tokens should differ")}
	if digestOne==digestTwo{t.Fatal("digests should differ")}
	if TokenDigest(one)!=digestOne{t.Fatal("digest mismatch")}
	if len(digestOne)!=64{t.Fatalf("digest length=%d",len(digestOne))}
	if len(one)<40{t.Fatalf("token too short: %d",len(one))}
}

func TestSessionValidationLifecycle(t *testing.T) {
	now:=time.Now().UTC()
	token:="session-token"
	valid:=Session{ID:"ses",TokenHash:TokenDigest(token),ExpiresAt:now.Add(time.Hour)}
	tests:=[]struct{name,token string;session Session;at time.Time;kind error}{
		{name:"valid",token:token,session:valid,at:now},
		{name:"wrong token",token:"other",session:valid,at:now,kind:platform.ErrUnauthorized},
		{name:"blank token",session:valid,at:now,kind:platform.ErrUnauthorized},
		{name:"expired boundary",token:token,session:valid,at:now.Add(time.Hour),kind:platform.ErrExpired},
		{name:"expired after",token:token,session:valid,at:now.Add(2*time.Hour),kind:platform.ErrExpired},
		{name:"valid just before",token:token,session:valid,at:now.Add(time.Hour-time.Nanosecond)},
	}
	revoked:=valid
	revokedAt:=now.Add(-time.Minute)
	revoked.RevokedAt=&revokedAt
	tests=append(tests,struct{name,token string;session Session;at time.Time;kind error}{name:"revoked",token:token,session:revoked,at:now,kind:platform.ErrUnauthorized})
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){err:=test.session.Validate(test.token,test.at);if test.kind!=nil{if !errors.Is(err,test.kind){t.Fatalf("error=%v want %v",err,test.kind)};return};if err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}

func TestAuthorizeRoles(t *testing.T) {
	tests:=[]struct{name string;role Role;allowed []Role;wantErr bool}{
		{name:"operator allowed",role:Operator,allowed:[]Role{Operator}},
		{name:"operator among roles",role:Operator,allowed:[]Role{ComplianceReviewer,Operator}},
		{name:"reviewer allowed",role:ComplianceReviewer,allowed:[]Role{ComplianceReviewer}},
		{name:"controller allowed",role:MissionController,allowed:[]Role{MissionController}},
		{name:"operator forbidden",role:Operator,allowed:[]Role{ComplianceReviewer},wantErr:true},
		{name:"reviewer forbidden",role:ComplianceReviewer,allowed:[]Role{Operator,MissionController},wantErr:true},
		{name:"unknown forbidden",role:"unknown",allowed:[]Role{Operator,ComplianceReviewer,MissionController},wantErr:true},
		{name:"empty allowed",role:Operator,wantErr:true},
	}
	for _,test:=range tests{t.Run(test.name,func(t *testing.T){err:=Authorize(test.role,test.allowed...);if test.wantErr&&!errors.Is(err,platform.ErrForbidden){t.Fatalf("expected forbidden, got %v",err)};if !test.wantErr&&err!=nil{t.Fatalf("unexpected error: %v",err)}})}
}
