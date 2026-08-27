package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/audit"
	"github.com/VanceMichael/orbital-delivery-command/internal/incident"
	"github.com/VanceMichael/orbital-delivery-command/internal/mission"
	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
	"github.com/VanceMichael/orbital-delivery-command/internal/service"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
)

func contextWithTimeout(r *http.Request,duration time.Duration)(context.Context,context.CancelFunc){return context.WithTimeout(r.Context(),duration)}

type Server struct {
	store *store.Store
	sessions *service.SessionService
	missions *service.MissionService
	resources *service.ResourceService
	delivery *service.DeliveryService
	operations *service.OperationsService
	logger *slog.Logger
	mux *http.ServeMux
}

func New(database *store.Store,sessions *service.SessionService,missions *service.MissionService,resources *service.ResourceService,deliveryService *service.DeliveryService,operations *service.OperationsService,logger *slog.Logger)*Server{
	server:=&Server{store:database,sessions:sessions,missions:missions,resources:resources,delivery:deliveryService,operations:operations,logger:logger,mux:http.NewServeMux()}
	server.routes()
	return server
}

func (s *Server) Handler()http.Handler{return recovery(s.logger,logging(s.logger,requestID(s.mux)))}

func (s *Server) routes(){
	s.mux.HandleFunc("GET /healthz",s.health)
	s.mux.HandleFunc("GET /readyz",s.ready)
	s.mux.HandleFunc("POST /v1/sessions",s.login)
	s.mux.Handle("DELETE /v1/sessions/current",s.authenticated(http.HandlerFunc(s.logout)))
	s.mux.Handle("POST /v1/missions",s.authenticated(http.HandlerFunc(s.createMission)))
	s.mux.Handle("GET /v1/missions/{id}",s.authenticated(http.HandlerFunc(s.getMission)))
	s.mux.Handle("POST /v1/missions/{id}/activate",s.authenticated(http.HandlerFunc(s.activateMission)))
	s.mux.Handle("POST /v1/compliance/{mission_id}/decisions",s.authenticated(http.HandlerFunc(s.decideCompliance)))
	s.mux.Handle("POST /v1/payloads/{mission_id}/revisions",s.authenticated(http.HandlerFunc(s.addPayload)))
	s.mux.Handle("POST /v1/incidents",s.authenticated(http.HandlerFunc(s.openIncident)))
	s.mux.Handle("GET /v1/audit-events",s.authenticated(http.HandlerFunc(s.listAudit)))
}

type apiError struct{Code string `json:"code"`;Message string `json:"message"`;RequestID string `json:"request_id"`}
type envelope struct{Data any `json:"data,omitempty"`;Error *apiError `json:"error,omitempty"`}

func (s *Server) health(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,envelope{Data:map[string]string{"status":"alive"}})}
func (s *Server) ready(w http.ResponseWriter,r *http.Request){ctx,cancel:=contextWithTimeout(r,2*time.Second);defer cancel();if err:=s.store.Ping(ctx);err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusOK,envelope{Data:map[string]string{"status":"ready"}})}

func (s *Server) login(w http.ResponseWriter,r *http.Request){var input struct{Username string `json:"username"`;Password string `json:"password"`};if err:=decode(r,&input);err!=nil{s.writeError(w,r,err);return};token,session,err:=s.sessions.Login(r.Context(),input.Username,input.Password);if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusCreated,envelope{Data:map[string]any{"token":token,"expires_at":session.ExpiresAt,"role":session.Role}})}
func (s *Server) logout(w http.ResponseWriter,r *http.Request){principal,_:=principalFrom(r.Context());if err:=s.sessions.Logout(r.Context(),principal);err!=nil{s.writeError(w,r,err);return};w.WriteHeader(http.StatusNoContent)}

func (s *Server) createMission(w http.ResponseWriter,r *http.Request){var input mission.CreateCommand;if err:=decode(r,&input);err!=nil{s.writeError(w,r,err);return};principal,_:=principalFrom(r.Context());value,err:=s.missions.Create(r.Context(),principal,requestIDFrom(r.Context()),input);if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusCreated,envelope{Data:value})}
func (s *Server) getMission(w http.ResponseWriter,r *http.Request){value,err:=s.store.Mission(r.Context(),r.PathValue("id"));if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusOK,envelope{Data:value})}
func (s *Server) activateMission(w http.ResponseWriter,r *http.Request){principal,_:=principalFrom(r.Context());value,clearance,err:=s.missions.Activate(r.Context(),principal,requestIDFrom(r.Context()),r.PathValue("id"));if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusOK,envelope{Data:map[string]any{"mission":value,"compliance_case":clearance}})}

func (s *Server) decideCompliance(w http.ResponseWriter,r *http.Request){var input struct{Approved bool `json:"approved"`;Reason string `json:"reason"`;ValidityHours int `json:"validity_hours"`};if err:=decode(r,&input);err!=nil{s.writeError(w,r,err);return};principal,_:=principalFrom(r.Context());value,err:=s.operations.DecideCompliance(r.Context(),principal,requestIDFrom(r.Context()),r.PathValue("mission_id"),input.Approved,input.Reason,time.Duration(input.ValidityHours)*time.Hour);if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusOK,envelope{Data:value})}
func (s *Server) addPayload(w http.ResponseWriter,r *http.Request){var input struct{ManifestDigest string `json:"manifest_digest"`;MassGrams int64 `json:"mass_grams"`;PowerMilliwatts int64 `json:"power_milliwatts"`};if err:=decode(r,&input);err!=nil{s.writeError(w,r,err);return};principal,_:=principalFrom(r.Context());value,err:=s.operations.AddPayloadRevision(r.Context(),principal,requestIDFrom(r.Context()),r.PathValue("mission_id"),input.ManifestDigest,input.MassGrams,input.PowerMilliwatts);if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusCreated,envelope{Data:value})}
func (s *Server) openIncident(w http.ResponseWriter,r *http.Request){var input struct{MissionID string `json:"mission_id"`;Severity incident.Severity `json:"severity"`;Summary string `json:"summary"`};if err:=decode(r,&input);err!=nil{s.writeError(w,r,err);return};principal,_:=principalFrom(r.Context());value,err:=s.operations.OpenIncident(r.Context(),principal,requestIDFrom(r.Context()),input.MissionID,input.Severity,input.Summary);if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusCreated,envelope{Data:value})}
func (s *Server) listAudit(w http.ResponseWriter,r *http.Request){limit:=parseInteger(r.URL.Query().Get("limit"),50);offset:=parseInteger(r.URL.Query().Get("offset"),0);values,err:=s.store.AuditEvents(r.Context(),audit.Filter{ActorID:r.URL.Query().Get("actor_id"),ObjectType:r.URL.Query().Get("object_type"),ObjectID:r.URL.Query().Get("object_id"),Action:r.URL.Query().Get("action"),Limit:limit,Offset:offset});if err!=nil{s.writeError(w,r,err);return};writeJSON(w,http.StatusOK,envelope{Data:values})}

func (s *Server) authenticated(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){header:=strings.TrimSpace(r.Header.Get("Authorization"));if !strings.HasPrefix(header,"Bearer "){s.writeError(w,r,platform.Wrap(platform.ErrUnauthorized,"http.auth","session","","bearer token required",nil));return};principal,err:=s.sessions.Authenticate(r.Context(),strings.TrimSpace(strings.TrimPrefix(header,"Bearer ")));if err!=nil{s.writeError(w,r,err);return};next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),principalKey,principal)))})}

func decode(r *http.Request,target any)error{defer r.Body.Close();decoder:=json.NewDecoder(io.LimitReader(r.Body,1<<20));decoder.DisallowUnknownFields();if err:=decoder.Decode(target);err!=nil{return platform.Wrap(platform.ErrInvalid,"http.decode","request","","invalid JSON body",err)};if decoder.Decode(&struct{}{})!=io.EOF{return platform.Wrap(platform.ErrInvalid,"http.decode","request","","multiple JSON values",nil)};return nil}
func writeJSON(w http.ResponseWriter,status int,value any){w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(value)}
func (s *Server) writeError(w http.ResponseWriter,r *http.Request,err error){status:=http.StatusInternalServerError;switch{case errors.Is(err,platform.ErrUnauthorized):status=http.StatusUnauthorized;case errors.Is(err,platform.ErrForbidden):status=http.StatusForbidden;case errors.Is(err,platform.ErrNotFound):status=http.StatusNotFound;case errors.Is(err,platform.ErrInvalid):status=http.StatusBadRequest;case errors.Is(err,platform.ErrConflict),errors.Is(err,platform.ErrVersion),errors.Is(err,platform.ErrCapacity),errors.Is(err,platform.ErrInvalidState):status=http.StatusConflict;case errors.Is(err,platform.ErrUnavailable):status=http.StatusServiceUnavailable};message:=err.Error();if status>=500{message="service unavailable"};s.logger.Error("request failed","request_id",requestIDFrom(r.Context()),"method",r.Method,"path",r.URL.Path,"code",platform.Code(err),"error",err);writeJSON(w,status,envelope{Error:&apiError{Code:platform.Code(err),Message:message,RequestID:requestIDFrom(r.Context())}})}

func logging(logger *slog.Logger,next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){started:=time.Now();next.ServeHTTP(w,r);logger.Info("request","request_id",requestIDFrom(r.Context()),"method",r.Method,"path",r.URL.Path,"duration",time.Since(started))})}
func recovery(logger *slog.Logger,next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){defer func(){if value:=recover();value!=nil{logger.Error("panic recovered","request_id",requestIDFrom(r.Context()),"panic",value,"stack",string(debug.Stack()));writeJSON(w,http.StatusInternalServerError,envelope{Error:&apiError{Code:"internal",Message:"internal server error",RequestID:requestIDFrom(r.Context())}})}}();next.ServeHTTP(w,r)})}
func parseInteger(value string,fallback int)int{if value==""{return fallback};parsed,err:=strconv.Atoi(value);if err!=nil{return fallback};return parsed}
