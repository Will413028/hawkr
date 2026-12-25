package reply

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type BlockKind string

const (
	Understood BlockKind = "UNDERSTOOD"
	Context    BlockKind = "CONTEXT"
	Rationale  BlockKind = "RATIONALE"
	Warning    BlockKind = "WARNING"
	NextStep   BlockKind = "NEXT_STEP"
	Complete   BlockKind = "COMPLETE"
)

type Block struct {
	Kind BlockKind
	Text string
}

type Args struct {
	Missing  []model.SlotKey
	Rejected []slots.Rejection
}

func Render(l uitext.Locale, p planner.Plan, a Args) []Block {
	blocks := render(l, p, a)
	if len(p.Adjusted) > 0 {
		items := make([]string, 0, len(p.Adjusted))
		for _, r := range p.Adjusted {
			items = append(items, pair(l, SlotLabel(l, r.Key), RejectionReason(l, r)))
		}
		blocks = append(blocks, Block{Warning, text.ReplyAdjustedWarning(l, text.ReplyAdjustedWarningArgs{Items: join(l, items)}).String()})
	}
	return blocks
}

func render(l uitext.Locale, p planner.Plan, a Args) []Block {
	switch p.Act {
	case planner.AckAndAskRequired:
		var blocks []Block
		if len(p.Salient) > 0 {
			blocks = append(blocks, Block{Understood, text.ReplyAckRequiredRecorded(l, text.ReplyAckRequiredRecordedArgs{Facts: join(l, facts(l, p.Salient))}).String()})
		} else {
			blocks = append(blocks, Block{Understood, text.ReplyAckRequiredReceived(l).String()})
		}
		if len(a.Missing) > 0 {
			blocks = append(blocks, Block{NextStep, text.ReplyAckRequiredMissing(l, text.ReplyAckRequiredMissingArgs{Missing: join(l, slotLabels(l, a.Missing))}).String()})
		}
		return blocks
	case planner.AckAndAskOptional:
		return []Block{
			{Understood, text.ReplyAckOptionalUnderstood(l).String()},
			{NextStep, questionPrompt(l, p)},
		}
	case planner.CorrectionApplied:
		blocks := []Block{{Understood, text.ReplyCorrectionUpdated(l, text.ReplyCorrectionUpdatedArgs{Facts: join(l, facts(l, p.Salient))}).String()}}
		if step := nextStep(l, p, a); step != "" {
			blocks = append(blocks, Block{NextStep, step})
		}
		return blocks
	case planner.InputRejected:
		var items []string
		for _, r := range a.Rejected {
			if r.Reason == slots.ReasonTruncated {
				continue
			}
			items = append(items, pair(l, SlotLabel(l, r.Key), RejectionReason(l, r)))
		}
		next := text.ReplyRejectedNext(l).String()
		if isItemDisambiguation(p) {
			next = questionPrompt(l, p)
		}
		return []Block{
			{Warning, text.ReplyRejectedWarning(l, text.ReplyRejectedWarningArgs{Items: join(l, items)}).String()},
			{NextStep, next},
		}
	case planner.RequestBasicsReady:
		return []Block{
			{Understood, text.ReplyBasicsReadyUnderstood(l).String()},
			{NextStep, text.ReplyBasicsReadyNext(l).String()},
		}
	case planner.RfqReconfirmRequired:
		return []Block{
			{Warning, text.ReplyReconfirmWarning(l).String()},
			{NextStep, text.ReplyReconfirmNext(l).String()},
		}
	case planner.PublicationApprovalRequired:
		return []Block{
			{Complete, text.ReplyApprovalComplete(l).String()},
			{Rationale, text.ReplyApprovalRationale(l).String()},
		}
	case planner.ItemNeedsDisambiguation:
		return []Block{{NextStep, questionPrompt(l, p)}}
	}
	return nil
}

func ReferenceImages(l uitext.Locale, count int) string {
	return text.AnswerReferenceImages(l, text.AnswerReferenceImagesArgs{Count: count}).String()
}

func TextFallback(blocks []Block) string {
	texts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		texts = append(texts, b.Text)
	}
	return strings.Join(texts, " ")
}

func nextStep(l uitext.Locale, p planner.Plan, a Args) string {
	switch {
	case isItemDisambiguation(p):
		return questionPrompt(l, p)
	case len(a.Missing) > 0:
		return text.ReplyAckRequiredMissing(l, text.ReplyAckRequiredMissingArgs{Missing: join(l, slotLabels(l, a.Missing))}).String()
	case p.Question != nil:
		return questionPrompt(l, p)
	}
	return ""
}

func isItemDisambiguation(p planner.Plan) bool {
	return p.Question != nil && p.Question.Slot == slots.ItemDisambiguation
}

func slotLabels(l uitext.Locale, keys []model.SlotKey) []string {
	labels := make([]string, 0, len(keys))
	for _, k := range keys {
		labels = append(labels, SlotLabel(l, k))
	}
	return labels
}

func questionPrompt(l uitext.Locale, p planner.Plan) string {
	if p.Question == nil {
		return ""
	}
	return Prompt(l, p.Question.Prompt)
}

func facts(l uitext.Locale, recorded []slots.Recorded) []string {
	out := make([]string, 0, len(recorded))
	for _, r := range recorded {
		out = append(out, pair(l, SlotLabel(l, r.Key), RecordedValue(l, r)))
	}
	return out
}

func pair(l uitext.Locale, label, content string) string {
	return text.FactPair(l, text.FactPairArgs{Label: label, Content: content}).String()
}

func join(l uitext.Locale, items []string) string {
	return strings.Join(items, text.ListSeparator(l).String())
}
