package audit

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type Event struct {
	ID string `json:"id"`
	ActorID string `json:"actor_id"`
	RequestID string `json:"request_id"`
	Action string `json:"action"`
	ObjectType string `json:"object_type"`
	ObjectID string `json:"object_id"`
	Result string `json:"result"`
	Details json.RawMessage `json:"details"`
	CreatedAt time.Time `json:"created_at"`
}

func New(actor, requestID, action, objectType, objectID, result string, details any, now time.Time) (Event, error) {
	values := []string{actor, requestID, action, objectType, objectID, result}
	for _, value := range values { if strings.TrimSpace(value) == "" { return Event{}, platform.Wrap(platform.ErrInvalid, "audit.new", objectType, objectID, "audit identity fields required", nil) } }
	payload, err := json.Marshal(details)
	if err != nil { return Event{}, platform.Wrap(platform.ErrInvalid, "audit.new", objectType, objectID, "details are not serializable", err) }
	return Event{ActorID:actor, RequestID:requestID, Action:action, ObjectType:objectType, ObjectID:objectID, Result:result, Details:payload, CreatedAt:now.UTC()}, nil
}

func Clone(events []Event) []Event {
	result := make([]Event, len(events))
	for index, event := range events { result[index] = event; result[index].Details = append(json.RawMessage(nil), event.Details...) }
	return result
}

type Filter struct { ActorID, ObjectType, ObjectID, Action string; From, To *time.Time; Limit, Offset int }

func (f Filter) Normalize() (Filter, error) {
	if f.Limit == 0 { f.Limit = 50 }
	if f.Limit < 1 || f.Limit > 200 || f.Offset < 0 { return Filter{}, platform.Wrap(platform.ErrInvalid, "audit.filter", "audit", "", "invalid pagination", nil) }
	if f.From != nil && f.To != nil && f.To.Before(*f.From) { return Filter{}, platform.Wrap(platform.ErrInvalid, "audit.filter", "audit", "", "invalid time range", nil) }
	return f, nil
}
