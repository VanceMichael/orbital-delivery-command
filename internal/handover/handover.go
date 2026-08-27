package handover

import (
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/platform"
)

type BatchStatus string

const (
	BatchOpen BatchStatus = "open"
	BatchReviewing BatchStatus = "reviewing"
	BatchCompleted BatchStatus = "completed"
	BatchCancelled BatchStatus = "cancelled"
)

type ItemStatus string

const (
	ItemPending ItemStatus = "pending"
	ItemAccepted ItemStatus = "accepted"
	ItemRejected ItemStatus = "rejected"
)

type Batch struct {
	ID string
	MissionID string
	PartnerCode string
	Status BatchStatus
	ExpectedItems int
	AcceptedItems int
	RejectedItems int
	Version int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Item struct {
	ID string
	BatchID string
	ExternalRef string
	Kind string
	Digest string
	Status ItemStatus
	RejectionReason string
	AcceptedAt *time.Time
	Version int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewBatch(missionID,partnerCode string,expected int,now time.Time)(Batch,error){
	missionID=strings.TrimSpace(missionID)
	partnerCode=strings.ToUpper(strings.TrimSpace(partnerCode))
	if missionID==""{
		return Batch{},platform.Wrap(platform.ErrInvalid,"handover.new_batch","mission","","mission is required",nil)
	}
	if len(partnerCode)<3||len(partnerCode)>20{
		return Batch{},platform.Wrap(platform.ErrInvalid,"handover.new_batch","partner",partnerCode,"partner code length is invalid",nil)
	}
	if expected<1||expected>500{
		return Batch{},platform.Wrap(platform.ErrInvalid,"handover.new_batch","batch","","expected item count must be between 1 and 500",nil)
	}
	return Batch{
		MissionID:missionID,
		PartnerCode:partnerCode,
		Status:BatchOpen,
		ExpectedItems:expected,
		Version:1,
		CreatedAt:now.UTC(),
		UpdatedAt:now.UTC(),
	},nil
}

func NewItem(batchID,externalRef,kind,digest string,now time.Time)(Item,error){
	batchID=strings.TrimSpace(batchID)
	externalRef=strings.TrimSpace(externalRef)
	kind=strings.TrimSpace(kind)
	digest=strings.TrimSpace(digest)
	if batchID==""||externalRef==""||kind==""{
		return Item{},platform.Wrap(platform.ErrInvalid,"handover.new_item","batch",batchID,"batch, external reference and kind are required",nil)
	}
	if len(digest)!=64{
		return Item{},platform.Wrap(platform.ErrInvalid,"handover.new_item","item",externalRef,"digest must be SHA-256",nil)
	}
	return Item{
		BatchID:batchID,
		ExternalRef:externalRef,
		Kind:kind,
		Digest:digest,
		Status:ItemPending,
		Version:1,
		CreatedAt:now.UTC(),
		UpdatedAt:now.UTC(),
	},nil
}

func (b Batch) StartReview(actualItems int,now time.Time)(Batch,error){
	if b.Status!=BatchOpen{
		return Batch{},platform.Wrap(platform.ErrInvalidState,"handover.start_review","batch",b.ID,"batch is not open",nil)
	}
	if actualItems!=b.ExpectedItems{
		return Batch{},platform.Wrap(platform.ErrConflict,"handover.start_review","batch",b.ID,fmt.Sprintf("received %d of %d expected items",actualItems,b.ExpectedItems),nil)
	}
	b.Status=BatchReviewing
	b.Version++
	b.UpdatedAt=now.UTC()
	return b,nil
}

func (i Item) Decide(accepted bool,reason string,now time.Time)(Item,error){
	if i.Status!=ItemPending{
		return Item{},platform.Wrap(platform.ErrInvalidState,"handover.decide_item","item",i.ID,"item already decided",nil)
	}
	reason=strings.TrimSpace(reason)
	if !accepted&&len(reason)<8{
		return Item{},platform.Wrap(platform.ErrInvalid,"handover.decide_item","item",i.ID,"rejection reason is too short",nil)
	}
	i.UpdatedAt=now.UTC()
	i.Version++
	if accepted{
		at:=now.UTC()
		i.Status=ItemAccepted
		i.AcceptedAt=&at
		i.RejectionReason=""
	}else{
		i.Status=ItemRejected
		i.AcceptedAt=nil
		i.RejectionReason=reason
	}
	return i,nil
}

func (b Batch) ApplyDecision(previous,next Item)(Batch,error){
	if b.Status!=BatchReviewing{
		return Batch{},platform.Wrap(platform.ErrInvalidState,"handover.apply_decision","batch",b.ID,"batch is not under review",nil)
	}
	if previous.BatchID!=b.ID||next.BatchID!=b.ID||previous.ID!=next.ID{
		return Batch{},platform.Wrap(platform.ErrConflict,"handover.apply_decision","batch",b.ID,"item does not belong to batch",nil)
	}
	if previous.Status!=ItemPending{
		return Batch{},platform.Wrap(platform.ErrConflict,"handover.apply_decision","item",previous.ID,"previous decision is not pending",nil)
	}
	switch next.Status{
	case ItemAccepted:
		b.AcceptedItems++
	case ItemRejected:
		b.RejectedItems++
	default:
		return Batch{},platform.Wrap(platform.ErrInvalid,"handover.apply_decision","item",next.ID,"decision remains pending",nil)
	}
	if b.AcceptedItems+b.RejectedItems>b.ExpectedItems{
		return Batch{},platform.Wrap(platform.ErrConflict,"handover.apply_decision","batch",b.ID,"decision count exceeds expected items",nil)
	}
	b.Version++
	b.UpdatedAt=next.UpdatedAt
	return b,nil
}

func (b Batch) Complete(now time.Time)(Batch,error){
	if b.Status!=BatchReviewing{
		return Batch{},platform.Wrap(platform.ErrInvalidState,"handover.complete","batch",b.ID,"batch is not under review",nil)
	}
	if b.AcceptedItems+b.RejectedItems!=b.ExpectedItems{
		return Batch{},platform.Wrap(platform.ErrConflict,"handover.complete","batch",b.ID,"not every item has a decision",nil)
	}
	b.Status=BatchCompleted
	b.Version++
	b.UpdatedAt=now.UTC()
	return b,nil
}

func (b Batch) Successful()bool{
	return b.Status==BatchCompleted&&b.AcceptedItems==b.ExpectedItems&&b.RejectedItems==0
}
