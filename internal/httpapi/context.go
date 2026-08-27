package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/VanceMichael/orbital-delivery-command/internal/service"
)

type contextKey string
const (
	requestIDKey contextKey="request_id"
	principalKey contextKey="principal"
)

func requestIDFrom(ctx context.Context)string{value,_:=ctx.Value(requestIDKey).(string);return value}
func principalFrom(ctx context.Context)(service.Principal,bool){value,ok:=ctx.Value(principalKey).(service.Principal);return value,ok}

func requestID(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){value:=strings.TrimSpace(r.Header.Get("X-Request-ID"));if value==""{bytes:=make([]byte,12);if _,err:=rand.Read(bytes);err==nil{value=hex.EncodeToString(bytes)}else{value="request-unavailable"}};w.Header().Set("X-Request-ID",value);next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),requestIDKey,value)))})}
