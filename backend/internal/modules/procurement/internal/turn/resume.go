package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const MaxFreeTextRunes = 2000

type ResumeInput struct {
	BuyerID         int64
	InterruptID     uuid.UUID
	ClientRequestID uuid.UUID
	OptionID        string
	FreeText        string
	Locale          uitext.Locale
}

type Resumed struct {
	RunID  uuid.UUID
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
		return Resumed{}, apperr.NotFound("找不到這個中斷")
	}
	if err != nil {
		return Resumed{}, fmt.Errorf("turn：讀取中斷：%w", err)
	}
	if irq.Status == "PENDING" {
		var p InterruptPayload
		if err := json.Unmarshal(irq.Payload, &p); err != nil {
			return Resumed{}, fmt.Errorf("turn：解析中斷 payload：%w", err)
		}
		if err := checkShape(p, in); err != nil {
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

func checkShape(p InterruptPayload, in ResumeInput) error {
	if utf8.RuneCountInString(trimtext.Trim(in.FreeText)) > MaxFreeTextRunes {
		return apperr.InvalidInputOn([]string{fieldFreeText}, "回答的文字不能超過 %d 個字元", MaxFreeTextRunes)
	}
	switch CheckAnswer(p, Answer{OptionID: in.OptionID, FreeText: in.FreeText}) {
	case "":
		return nil
	case InvalidNeedExactlyOne:
		return apperr.InvalidInputOn([]string{fieldOptionID, fieldFreeText}, "要選一個選項，或輸入文字")
	case InvalidBlankText:
		return apperr.InvalidInputOn([]string{fieldFreeText}, "回答的文字不能是空白")
	case InvalidOptionNotOnCard:
		return apperr.InvalidInputOn([]string{fieldOptionID}, "這個選項不在待回答的問題上")
	case InvalidUnknownStage, InvalidResolutionReject:
	}
	return apperr.InvalidInputOn([]string{fieldOptionID, fieldFreeText}, "這個問題無法用這個回答接續")
}
