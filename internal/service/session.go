package service

import (
	"context"
	"errors"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

type SessionService struct { store *store.Store; ttl time.Duration; salt string; now func()time.Time }
type Principal struct { UserID string; Role auth.Role; SessionID string }

func NewSessionService(database *store.Store,ttl time.Duration,salt string)*SessionService{return &SessionService{store:database,ttl:ttl,salt:salt,now:time.Now}}

func (s *SessionService) Bootstrap(ctx context.Context,username,password string)error{return s.BootstrapRole(ctx,username,password,auth.Operator)}

func (s *SessionService) BootstrapRole(ctx context.Context,username,password string,role auth.Role)error{_,err:=s.store.UserByUsername(ctx,username);if err==nil{return nil};if !errors.Is(err,platform.ErrNotFound){return err};if err:=auth.Authorize(role,auth.Operator,auth.ComplianceReviewer,auth.MissionController);err!=nil{return platform.Wrap(platform.ErrInvalid,"session.bootstrap","role",string(role),"unsupported bootstrap role",err)};user:=auth.User{ID:store.NewID("usr"),Username:username,PasswordHash:auth.HashPassword(password,s.salt),Role:role,Active:true};return s.store.CreateUser(ctx,user)}

func (s *SessionService) Login(ctx context.Context,username,password string)(string,auth.Session,error){user,err:=s.store.UserByUsername(ctx,username);if err!=nil{return "",auth.Session{},platform.Wrap(platform.ErrUnauthorized,"session.login","user","","invalid credentials",err)};if !user.Active||!auth.VerifyPassword(user.PasswordHash,password,s.salt){return "",auth.Session{},platform.Wrap(platform.ErrUnauthorized,"session.login","user",user.ID,"invalid credentials",nil)};token,digest,err:=auth.NewToken();if err!=nil{return "",auth.Session{},err};now:=s.now().UTC();session:=auth.Session{ID:store.NewID("ses"),UserID:user.ID,TokenHash:digest,Role:user.Role,ExpiresAt:now.Add(s.ttl),CreatedAt:now};if err:=s.store.SaveSession(ctx,session);err!=nil{return "",auth.Session{},err};return token,session,nil}

func (s *SessionService) Authenticate(ctx context.Context,token string)(Principal,error){digest:=auth.TokenDigest(token);session,err:=s.store.SessionByTokenHash(ctx,digest);if err!=nil{return Principal{},platform.Wrap(platform.ErrUnauthorized,"session.authenticate","session","","unknown session",err)};if err:=session.Validate(token,s.now().UTC());err!=nil{return Principal{},err};return Principal{UserID:session.UserID,Role:session.Role,SessionID:session.ID},nil}
func (s *SessionService) Logout(ctx context.Context,principal Principal)error{return s.store.RevokeSession(ctx,principal.SessionID,s.now().UTC())}
