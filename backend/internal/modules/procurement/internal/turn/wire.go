package turn

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/reply"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

type referenceImageJSON struct {
	ReferenceImageID string `json:"referenceImageId"`
}

type slotsJSON struct {
	Item           *string         `json:"item,omitempty"`
	Quantity       *int32          `json:"quantity,omitempty"`
	Unit           *string         `json:"unit,omitempty"`
	Spec           *string         `json:"spec,omitempty"`
	BudgetPerUnit  *moneyJSON      `json:"budgetPerUnit,omitempty"`
	DeliveryArea   *areaJSON       `json:"deliveryArea,omitempty"`
	DeliveryDate   *dateJSON       `json:"deliveryDate,omitempty"`
	ItemResolution *resolutionJSON `json:"itemResolution,omitempty"`

	ReferenceImages []referenceImageJSON `json:"referenceImages,omitempty"`
}

type areaJSON struct {
	RegionCode         string `json:"regionCode"`
	AdministrativeArea string `json:"administrativeArea"`
	Locality           string `json:"locality"`
}

type moneyJSON struct {
	CurrencyCode string `json:"currencyCode"`
	Units        string `json:"units"`
	Nanos        int32  `json:"nanos,omitempty"`
}

type dateJSON struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

type resolutionJSON struct {
	Kind         string `json:"kind"`
	Label        string `json:"label"`
	DisplayValue string `json:"displayValue"`
}

type rejectedJSON struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

type recordedJSON struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

type blockJSON struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type OptionJSON struct {
	OptionID string `json:"optionId"`
	Label    string `json:"label"`
}

type QuestionJSON struct {
	SlotKey       string       `json:"slotKey"`
	Prompt        string       `json:"prompt"`
	Options       []OptionJSON `json:"options,omitempty"`
	UnitOptions   []OptionJSON `json:"unitOptions,omitempty"`
	AllowFreeText bool         `json:"allowFreeText,omitempty"`
	CanSkip       bool         `json:"canSkip,omitempty"`
}

type interruptJSON struct {
	InterruptID string `json:"interruptId"`
	Kind        string `json:"kind"`
}

type turnResultJSON struct {
	RequestID        string         `json:"requestId"`
	ConversationID   string         `json:"conversationId"`
	RevisionID       string         `json:"revisionId"`
	Slots            slotsJSON      `json:"slots"`
	Rejected         []rejectedJSON `json:"rejected,omitempty"`
	MissingRequired  []string       `json:"missingRequired,omitempty"`
	RecordedThisTurn []recordedJSON `json:"recordedThisTurn,omitempty"`
	Reply            string         `json:"reply"`
	Question         *QuestionJSON  `json:"question,omitempty"`
	Blocks           []blockJSON    `json:"blocks,omitempty"`
	TextFallback     string         `json:"textFallback"`
	MessageID        string         `json:"messageId"`
	CreateTime       string         `json:"createTime"`
	RunID            string         `json:"runId,omitempty"`
	Interrupt        *interruptJSON `json:"interrupt,omitempty"`
}

const slotKeyPrefix = "SLOT_KEY_"

func slotKey(k model.SlotKey) string { return slotKeyPrefix + string(k) }

func slotsWire(s slots.Set) (slotsJSON, error) {
	out := slotsJSON{
		Item: s.Item, Quantity: s.Quantity, Spec: s.Spec,
	}
	for _, id := range s.Images {
		out.ReferenceImages = append(out.ReferenceImages, referenceImageJSON{ReferenceImageID: id.String()})
	}
	if s.Unit != nil {
		unit := "UNIT_" + *s.Unit
		out.Unit = &unit
	}
	if s.Destination != nil {
		out.DeliveryArea = &areaJSON{RegionCode: s.Destination.RegionCode, AdministrativeArea: s.Destination.AdministrativeArea, Locality: s.Destination.Locality}
	}
	if s.BudgetPerUnit != nil {
		if s.BudgetCurrency == nil {
			return slotsJSON{}, fmt.Errorf("turn：預算 %d 沒有幣別", *s.BudgetPerUnit)
		}
		m, err := money.ToProto(*s.BudgetCurrency, *s.BudgetPerUnit)
		if err != nil {
			return slotsJSON{}, fmt.Errorf("turn：預算轉成 Money：%w", err)
		}
		out.BudgetPerUnit = &moneyJSON{CurrencyCode: m.GetCurrencyCode(), Units: strconv.FormatInt(m.GetUnits(), 10), Nanos: m.GetNanos()}
	}
	if s.DeliveryDate != nil {
		out.DeliveryDate = &dateJSON{Year: s.DeliveryDate.Year(), Month: int(s.DeliveryDate.Month()), Day: s.DeliveryDate.Day()}
	}
	if s.Resolution != nil {
		out.ItemResolution = &resolutionJSON{Kind: "ITEM_RESOLUTION_KIND_" + string(s.Resolution.Kind), Label: s.Resolution.Label, DisplayValue: s.Resolution.DisplayValue()}
	}
	return out, nil
}

func questionWire(q *reply.RenderedQuestion) *QuestionJSON {
	if q == nil {
		return nil
	}
	conv := func(in []reply.RenderedOption) []OptionJSON {
		var out []OptionJSON
		for _, o := range in {
			out = append(out, OptionJSON{OptionID: o.ID, Label: o.Label})
		}
		return out
	}
	return &QuestionJSON{
		SlotKey: slotKey(q.Slot), Prompt: q.Prompt, Options: conv(q.Options), UnitOptions: conv(q.UnitOptions),
		AllowFreeText: q.AllowFreeText, CanSkip: q.CanSkip,
	}
}

func turnResultWire(d decision, ids turnIDs, now time.Time, interruptID uuid.UUID) (turnResultJSON, error) {
	slotsOut, err := slotsWire(d.next)
	if err != nil {
		return turnResultJSON{}, err
	}
	tr := turnResultJSON{
		RequestID: ids.request.String(), ConversationID: ids.conversation.String(), RevisionID: ids.revision.String(),
		Slots: slotsOut, Reply: d.replyText, Question: questionWire(d.question),
		TextFallback: d.replyText, MessageID: ids.turn.String(), CreateTime: now.UTC().Format(time.RFC3339Nano),
	}
	if ids.run != (uuid.UUID{}) {
		tr.RunID = ids.run.String()
	}
	for _, r := range d.rejected {
		name := r.Reason.ProtoName()
		if name == "" {
			return turnResultJSON{}, fmt.Errorf("turn：沒有對應的 proto 拒絕原因：%q", r.Reason)
		}
		tr.Rejected = append(tr.Rejected, rejectedJSON{Key: slotKey(r.Key), Reason: name})
	}
	for _, k := range d.missing {
		tr.MissingRequired = append(tr.MissingRequired, slotKey(k))
	}
	tr.RecordedThisTurn = d.recorded
	for _, b := range d.blocks {
		tr.Blocks = append(tr.Blocks, blockJSON{Kind: "BLOCK_KIND_" + string(b.Kind), Text: b.Text})
	}
	if interruptID != (uuid.UUID{}) {
		tr.Interrupt = &interruptJSON{InterruptID: interruptID.String(), Kind: "INTERRUPT_KIND_CLARIFICATION"}
	}
	return tr, nil
}

func turnResultEventOf(tr turnResultJSON) ([]byte, error) {
	b, err := json.Marshal(map[string]any{run.EventTurnResult: tr})
	if err != nil {
		return nil, fmt.Errorf("turn：組 turn_result 事件：%w", err)
	}
	return b, nil
}

func turnResultEvent(d decision, ids turnIDs, now time.Time, interruptID uuid.UUID) ([]byte, error) {
	tr, err := turnResultWire(d, ids, now, interruptID)
	if err != nil {
		return nil, err
	}
	return turnResultEventOf(tr)
}

const (
	StageGroup = "GROUP"

	StageItem = "ITEM"

	StageDescribe = "DESCRIBE"
)

type InterruptPayload struct {
	Stage      string             `json:"stage"`
	Query      string             `json:"query"`
	Candidates []PayloadCandidate `json:"candidates"`

	Root     *ids.CategoryID `json:"rootId,omitempty"`
	Question QuestionJSON    `json:"question"`
}

type PayloadCandidate struct {
	CategoryID ids.CategoryID `json:"categoryId"`
	Label      string         `json:"label"`
	Path       string         `json:"path"`
}
