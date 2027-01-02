package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const MaxFreeTextRunes = 2000

type ResumeInput struct {
	BuyerID         ids.BuyerID
	InterruptID     ids.AgentInterruptID
	ClientRequestID uuid.UUID
	OptionID        string
	FreeText        string
	Locale          uitext.Locale
}

type Resumed struct {
	RunID  ids.AgentRunID
	Status string
}

type Resumer struct {
	Submitter run.Submitter
}

const (
	fieldOptionID = "OptionID"
	fieldFreeText = "FreeText"
)

func (r Resumer) Resume(ctx context.Context, in ResumeInput) (Resumed, error) {
	q := store.New(r.Submitter.DB.Conn(ctx))
	irq, err := q.GetInterruptForBuyer(ctx, store.GetInterruptForBuyerParams{ID: in.InterruptID, BuyerID: in.BuyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Resumed{}, apperr.ForUser(apperr.KindNotFound, proctext.ErrorInterruptNotFound(in.Locale))
	}
	if err != nil {
		return Resumed{}, fmt.Errorf("turn：讀取中斷：%w", err)
	}
	if irq.Status == "PENDING" {
		var p InterruptPayload
		if err := json.Unmarshal(irq.Payload, &p); err != nil {
			return Resumed{}, fmt.Errorf("turn：解析中斷 payload：%w", err)
		}
		if err := checkShape(in.Locale, p, in); err != nil {
			return Resumed{}, err
		}
	}
	id, err := r.Submitter.Resume(ctx, run.ResumeInput{
		BuyerID: in.BuyerID, InterruptID: in.InterruptID, ClientRequestID: in.ClientRequestID,
		Message: trimtext.Trim(in.FreeText), OptionID: in.OptionID, Locale: in.Locale,
	})
	if err != nil {
		return Resumed{}, err
	}
	got, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: id, BuyerID: in.BuyerID})
	if err != nil {
		return Resumed{}, fmt.Errorf("turn：讀取回答 run：%w", err)
	}
	return Resumed{RunID: got.ID, Status: got.Status}, nil
}

func checkShape(l uitext.Locale, p InterruptPayload, in ResumeInput) error {
	if utf8.RuneCountInString(trimtext.Trim(in.FreeText)) > MaxFreeTextRunes {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerTooLong(l, proctext.ErrorAnswerTooLongArgs{Max: MaxFreeTextRunes})).On(fieldFreeText)
	}
	switch CheckAnswer(p, Answer{OptionID: in.OptionID, FreeText: in.FreeText}) {
	case "":
		return nil
	case InvalidNeedExactlyOne:
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorOptionOrTextRequired(l)).On(fieldOptionID, fieldFreeText)
	case InvalidBlankText:
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerBlank(l)).On(fieldFreeText)
	case InvalidOptionNotOnCard:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "option is not on the pending question").On(fieldOptionID)
	case InvalidUnknownStage, InvalidResolutionReject:
	}
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "the question cannot be resumed with this answer").On(fieldOptionID, fieldFreeText)
}
