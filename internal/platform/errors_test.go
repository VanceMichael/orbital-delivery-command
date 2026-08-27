package platform

import (
	"errors"
	"testing"
)

func TestErrorChainAndCode(t *testing.T){
	root:=errors.New("disk full")
	value:=Wrap(ErrUnavailable,"audit.write","audit","aud_1","persist event",root)
	if !errors.Is(value,ErrUnavailable){t.Fatal("kind lost")}
	if !errors.Is(value,root){t.Fatal("cause lost")}
	if Code(value)!="unavailable"{t.Fatalf("code=%s",Code(value))}
	if value.Error()==""{t.Fatal("empty error")}
	cases:=[]struct{err error;code string}{{ErrInvalid,"invalid_input"},{ErrUnauthorized,"unauthorized"},{ErrForbidden,"forbidden"},{ErrNotFound,"not_found"},{ErrVersion,"version_conflict"},{ErrConflict,"conflict"},{ErrCapacity,"capacity_exhausted"},{ErrExpired,"expired"},{ErrInvalidState,"invalid_state"},{errors.New("unknown"),"internal"}}
	for _,test:=range cases{if got:=Code(test.err);got!=test.code{t.Fatalf("%v code=%s want %s",test.err,got,test.code)}}
}
