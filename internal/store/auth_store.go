package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

func (s *Store) CreateUser(ctx context.Context, user auth.User) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO users(id,username,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?)`, user.ID,user.Username,user.PasswordHash,user.Role,user.Active,formatTime(s.now()))
	if err != nil { return mapError("store.create_user","user",user.ID,err) }
	return nil
}

func (s *Store) UserByUsername(ctx context.Context, username string) (auth.User,error) {
	var user auth.User
	err := s.db.QueryRowContext(ctx, `SELECT id,username,password_hash,role,active FROM users WHERE username=?`, username).Scan(&user.ID,&user.Username,&user.PasswordHash,&user.Role,&user.Active)
	if err != nil { return auth.User{},mapError("store.user_by_username","user",username,err) }
	return user,nil
}

func (s *Store) SaveSession(ctx context.Context, session auth.Session) error {
	_,err:=s.db.ExecContext(ctx,`INSERT INTO sessions(id,user_id,token_hash,role,expires_at,revoked_at,created_at) VALUES(?,?,?,?,?,?,?)`,session.ID,session.UserID,session.TokenHash,session.Role,formatTime(session.ExpiresAt),nullableTime(session.RevokedAt),formatTime(session.CreatedAt))
	if err!=nil{return mapError("store.save_session","session",session.ID,err)}
	return nil
}

func (s *Store) SessionByTokenHash(ctx context.Context, digest string) (auth.Session,error) {
	var value auth.Session
	var expires string
	var revoked sql.NullString
	var created string
	err:=s.db.QueryRowContext(ctx,`SELECT id,user_id,token_hash,role,expires_at,revoked_at,created_at FROM sessions WHERE token_hash=?`,digest).Scan(&value.ID,&value.UserID,&value.TokenHash,&value.Role,&expires,&revoked,&created)
	if err!=nil{return auth.Session{},mapError("store.session_by_token","session","",err)}
	value.ExpiresAt,err=parseTime(expires);if err!=nil{return auth.Session{},platform.Wrap(platform.ErrUnavailable,"store.session_by_token","session",value.ID,"invalid expiry",err)}
	value.RevokedAt,err=parseNullable(revoked);if err!=nil{return auth.Session{},platform.Wrap(platform.ErrUnavailable,"store.session_by_token","session",value.ID,"invalid revocation",err)}
	value.CreatedAt,err=parseTime(created);if err!=nil{return auth.Session{},platform.Wrap(platform.ErrUnavailable,"store.session_by_token","session",value.ID,"invalid creation",err)}
	return value,nil
}

func (s *Store) RevokeSession(ctx context.Context, id string, now time.Time) error {
	result,err:=s.db.ExecContext(ctx,`UPDATE sessions SET revoked_at=? WHERE id=? AND revoked_at IS NULL`,formatTime(now),id)
	if err!=nil{return mapError("store.revoke_session","session",id,err)}
	count,_:=result.RowsAffected();if count==0{return platform.Wrap(platform.ErrNotFound,"store.revoke_session","session",id,"active session not found",nil)}
	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64,error) {
	result,err:=s.db.ExecContext(ctx,`DELETE FROM sessions WHERE expires_at<=? OR (revoked_at IS NOT NULL AND revoked_at<=?)`,formatTime(now),formatTime(now.Add(-24*time.Hour)))
	if err!=nil{return 0,mapError("store.delete_expired_sessions","session","",err)}
	count,_:=result.RowsAffected();return count,nil
}
