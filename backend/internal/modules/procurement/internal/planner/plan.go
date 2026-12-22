package planner

import (
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
)

type Act string

const (
	AckAndAskRequired           Act = "ACK_AND_ASK_REQUIRED"
	AckAndAskOptional           Act = "ACK_AND_ASK_OPTIONAL"
	CorrectionApplied           Act = "CORRECTION_APPLIED"
	InputRejected               Act = "INPUT_REJECTED"
	RequestBasicsReady          Act = "REQUEST_BASICS_READY"
	RfqReconfirmRequired        Act = "RFQ_RECONFIRM_REQUIRED"
	PublicationApprovalRequired Act = "PUBLICATION_APPROVAL_REQUIRED"
	ItemNeedsDisambiguation     Act = "ITEM_NEEDS_DISAMBIGUATION"
)

var All = []Act{
	AckAndAskRequired, AckAndAskOptional, CorrectionApplied, InputRejected,
	RequestBasicsReady, RfqReconfirmRequired, PublicationApprovalRequired,
	ItemNeedsDisambiguation,
}

type RfqState int

const (
	RfqNone RfqState = iota

	RfqStale

	RfqConfirmed
)

const MaxSalientFacts = 2

type Input struct {
	Current, Next slots.Set
	Rejected      []slots.Rejection
	Recorded      []slots.Recorded

	Question *Question
	Rfq      RfqState

	PrevStreak   int
	Skipped      []model.SlotKey
	CapExhausted bool
}

type Plan struct {
	Act     Act
	Salient []slots.Recorded

	Adjusted []slots.Rejection
	Question *Question

	OptionalStreak int
	Skipped        []model.SlotKey
}

func Decide(in Input) Plan {
	rejected, adjusted := splitRejections(in.Rejected)
	corrected, others := splitCorrected(in)
	salient := append([]slots.Recorded{}, corrected...)
	for _, r := range others {
		if len(salient) >= MaxSalientFacts {
			break
		}
		salient = append(salient, r)
	}
	ready := len(in.Next.MissingRequired()) == 0
	return Plan{
		Act: selectAct(in, len(rejected) > 0, len(corrected) > 0), Salient: salient, Adjusted: adjusted, Question: in.Question,
		OptionalStreak: NextOptionalStreak(ready, in.Question, in.CapExhausted, in.PrevStreak),
		Skipped:        append([]model.SlotKey{}, in.Skipped...),
	}
}

func selectAct(in Input, rejected, corrected bool) Act {
	ready := len(in.Next.MissingRequired()) == 0
	switch {
	case rejected:
		return InputRejected
	case corrected:
		return CorrectionApplied
	case in.Question != nil && in.Question.Slot == slots.ItemDisambiguation:
		return ItemNeedsDisambiguation
	case !ready:
		return AckAndAskRequired
	case in.Rfq == RfqStale:
		return RfqReconfirmRequired
	case in.Rfq == RfqConfirmed:
		return PublicationApprovalRequired
	case in.Question != nil:
		return AckAndAskOptional
	}
	return RequestBasicsReady
}

func splitRejections(in []slots.Rejection) (rejected, adjusted []slots.Rejection) {
	for _, r := range in {
		if r.Reason == slots.ReasonTruncated {
			adjusted = append(adjusted, r)
		} else {
			rejected = append(rejected, r)
		}
	}
	return rejected, adjusted
}

func splitCorrected(in Input) (corrected, others []slots.Recorded) {
	for _, r := range in.Recorded {
		if wasSet(in.Current, r.Key) {
			corrected = append(corrected, r)
		} else {
			others = append(others, r)
		}
	}
	return corrected, others
}

func wasSet(s slots.Set, key model.SlotKey) bool {
	switch key {
	case slots.Item:
		return s.Item != nil
	case slots.Quantity:
		return s.Quantity != nil
	case slots.Unit:
		return s.Unit != nil
	case slots.Packaging:
		return s.Packaging != nil
	case slots.BudgetPerUnit:
		return s.BudgetPerUnit != nil
	case slots.DeliveryAddress:
		return s.Destination != nil
	case slots.DeliveryDate:
		return s.DeliveryDate != nil
	case slots.ExactMatchRequired:
		return s.ExactMatchRequired != nil
	}
	return false
}
