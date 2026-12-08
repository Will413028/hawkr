package turn

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/reply"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/resolver"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Answer struct {
	OptionID string
	FreeText string
}

type OutcomeKind int

const (
	OutcomeInvalid OutcomeKind = iota + 1

	OutcomeResolved

	OutcomeInterrupt
)

type InvalidReason string

const (
	InvalidNeedExactlyOne   InvalidReason = "NEED_EXACTLY_ONE_OF_OPTION_OR_TEXT"
	InvalidBlankText        InvalidReason = "BLANK_FREE_TEXT"
	InvalidOptionNotOnCard  InvalidReason = "OPTION_NOT_ON_CARD"
	InvalidUnknownStage     InvalidReason = "UNKNOWN_STAGE"
	InvalidResolutionReject InvalidReason = "RESOLUTION_REJECTED"
)

type Outcome struct {
	Kind       OutcomeKind
	Reason     InvalidReason
	Resolution *slots.Resolution
	Next       *InterruptPayload
	card       *pendingCard
}

func CheckAnswer(p InterruptPayload, a Answer) InvalidReason {
	if p.Stage != StageGroup && p.Stage != StageItem && p.Stage != StageDescribe {
		return InvalidUnknownStage
	}
	text := trimtext.Trim(a.FreeText)
	switch {
	case a.OptionID != "" && text != "":
		return InvalidNeedExactlyOne
	case a.OptionID == "" && a.FreeText == "":
		return InvalidNeedExactlyOne
	case a.OptionID == "" && text == "":
		return InvalidBlankText
	case a.OptionID != "" && !onCard(p, a.OptionID):
		return InvalidOptionNotOnCard
	}
	return ""
}

func ApplyAnswer(ctx context.Context, rs Resolver, l uitext.Locale, now time.Time, p InterruptPayload, a Answer) (Outcome, error) {
	if r := CheckAnswer(p, a); r != "" {
		return invalid(r), nil
	}
	if a.OptionID == "" {
		return applyText(ctx, rs, l, now, p, trimtext.Trim(a.FreeText))
	}
	if a.OptionID == planner.ItemOtherOptionID {
		return interrupt(l, describeCard(p.Query)), nil
	}
	c, ok := candidateOf(p, a.OptionID)
	if !ok {
		return invalid(InvalidOptionNotOnCard), nil
	}
	if p.Stage == StageGroup {
		return applyGroup(ctx, rs, l, now, p, c)
	}
	m, ok, err := rs.Leaf(ctx, c.CategoryID)
	if err != nil {
		return Outcome{}, fmt.Errorf("turn：查分類：%w", err)
	}
	if ok {
		if cur := usable(p.Query, []resolver.Match{m}, now); len(cur) == 1 {
			return resolvedOutcome(*cur[0].set.Resolution), nil
		}
	}
	res, err := rs.Resolve(ctx, p.Query)
	if err != nil {
		return Outcome{}, fmt.Errorf("turn：解析品項：%w", err)
	}
	current := usable(p.Query, res.Matches, now)
	if p.Root != nil {
		var inRoot []confirmed
		for _, h := range current {
			if h.match.RootID == *p.Root {
				inRoot = append(inRoot, h)
			}
		}
		current = inRoot
	}
	if len(current) == 0 {
		return interrupt(l, describeCard(p.Query)), nil
	}
	return decideMatches(l, p.Query, current), nil
}

func applyGroup(ctx context.Context, rs Resolver, l uitext.Locale, now time.Time, p InterruptPayload, group PayloadCandidate) (Outcome, error) {
	res, err := rs.Resolve(ctx, p.Query)
	if err != nil {
		return Outcome{}, fmt.Errorf("turn：解析品項：%w", err)
	}
	var inGroup []resolver.Match
	for _, m := range res.Matches {
		if m.RootID == group.CategoryID && m.Leaf {
			inGroup = append(inGroup, m)
		}
	}
	ms := usable(p.Query, inGroup, now)
	if len(ms) == 0 {
		leaves, err := rs.Leaves(ctx, group.CategoryID)
		if err != nil {
			return Outcome{}, fmt.Errorf("turn：讀大類的末層品項：%w", err)
		}
		ms = usable(p.Query, leaves, now)
		if len(ms) == 0 {
			return interrupt(l, describeCard(p.Query)), nil
		}
		return interrupt(l, buildCard(p.Query, matchesOf(ms))), nil
	}
	return decideMatches(l, p.Query, ms), nil
}

func applyText(ctx context.Context, rs Resolver, l uitext.Locale, now time.Time, p InterruptPayload, text string) (Outcome, error) {
	res, err := rs.Resolve(ctx, text)
	if err != nil {
		return Outcome{}, fmt.Errorf("turn：解析品項：%w", err)
	}
	term := res.BuyerTerm
	ms := usable(term, res.Matches, now)
	if len(ms) > 0 {
		return decideMatches(l, term, ms), nil
	}
	if p.Stage == StageDescribe {
		r, ok := accept(p.Query, slots.Resolution{Kind: slots.BuyerDescribed, Label: text}, now)
		if !ok {
			return invalid(InvalidResolutionReject), nil
		}
		return resolvedOutcome(r), nil
	}
	return interrupt(l, describeCard(p.Query)), nil
}

func decideMatches(l uitext.Locale, query string, ms []confirmed) Outcome {
	if len(ms) == 1 {
		return resolvedOutcome(*ms[0].set.Resolution)
	}
	return interrupt(l, buildCard(query, matchesOf(ms)))
}

func invalid(r InvalidReason) Outcome { return Outcome{Kind: OutcomeInvalid, Reason: r} }

func resolvedOutcome(r slots.Resolution) Outcome {
	return Outcome{Kind: OutcomeResolved, Resolution: &r}
}

func interrupt(l uitext.Locale, c *pendingCard) Outcome {
	p := c.payload
	p.Question = *questionWire(reply.Question(l, c.card))
	return Outcome{Kind: OutcomeInterrupt, Next: &p, card: &pendingCard{payload: p, card: c.card}}
}

func onCard(p InterruptPayload, id string) bool {
	for _, o := range p.Question.Options {
		if o.OptionID == id {
			return true
		}
	}
	return false
}

func candidateOf(p InterruptPayload, id string) (PayloadCandidate, bool) {
	for _, c := range p.Candidates {
		if planner.ItemOptionID(planner.ItemCandidate{CategoryID: c.CategoryID}) == id {
			return c, true
		}
	}
	return PayloadCandidate{}, false
}

func accept(query string, r slots.Resolution, now time.Time) (slots.Resolution, bool) {
	applied, _ := slots.Set{Item: &query}.Apply(slots.Patch{Resolution: &r}, now)
	if applied.Resolution == nil {
		return slots.Resolution{}, false
	}
	return *applied.Resolution, true
}

func usable(query string, ms []resolver.Match, now time.Time) []confirmed {
	return confirmable(slots.Set{Item: &query}, ms, now)
}

func matchesOf(cs []confirmed) []resolver.Match {
	out := make([]resolver.Match, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.match)
	}
	return out
}
