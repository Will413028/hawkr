package sanction

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TerminationStart(g seller.TerminationGround, now time.Time) time.Time {
	if g == seller.GroundNotice {
		return now.Add(NoticePeriod)
	}
	return now
}

type TerminationEffect struct {
	Ground      seller.TerminationGround
	EffectiveAt *time.Time
}

func NewTerminationEffect(g seller.TerminationGround, now time.Time) TerminationEffect {
	e := TerminationEffect{Ground: g}
	if start := TerminationStart(g, now); start.After(now) {
		e.EffectiveAt = &start
	}
	return e
}

func NewTerminationEffects(grounds []seller.TerminationGround, now time.Time) []TerminationEffect {
	out := make([]TerminationEffect, len(grounds))
	for i, g := range grounds {
		out[i] = NewTerminationEffect(g, now)
	}
	return out
}

func (e TerminationEffect) Message() uitext.Message {
	if e.EffectiveAt == nil {
		if age := e.Ground.CitedFindingMinAge(); age > 0 {
			return text.TerminationEffectImmediateMaterialBreach(text.TerminationEffectImmediateMaterialBreachArgs{Days: int(age / (24 * time.Hour))})
		}
		if e.Ground == seller.GroundLinkedAccount {
			return text.TerminationEffectImmediateLinkedAccount()
		}
		return text.TerminationEffectImmediate()
	}
	return text.TerminationEffectScheduled(text.TerminationEffectScheduledArgs{
		Days: int(NoticePeriod / (24 * time.Hour)),
		Time: uitext.FormatDateTime(uitext.ZhTW, *e.EffectiveAt),
	})
}
