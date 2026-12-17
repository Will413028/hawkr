package sellerside

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const TargetDraft = "draft"

func ParseVersion(field, raw string) (int32, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v <= 0 {
		return 0, apperr.InvalidInputOn([]string{field}, "%s 不是有效的版本", field)
	}
	return int32(v), nil
}

const draftSizeConstraint = "seller_response_drafts_payload_size_check"

func isDraftTooLarge(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23514" && pg.ConstraintName == draftSizeConstraint
}

func (s Service) UpsertDraft(ctx context.Context, storeID int64, publicationID uuid.UUID, expectedDraftVersion string, in model.QuoteInput) (model.SellerDraft, error) {
	if err := s.check(); err != nil {
		return model.SellerDraft{}, err
	}
	expected, err := ParseVersion("expected_draft_version", expectedDraftVersion)
	if err != nil {
		return model.SellerDraft{}, err
	}
	normalized, payload, err := NormalizeDraft(in)
	if err != nil {
		return model.SellerDraft{}, err
	}
	var out model.SellerDraft
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.guardWrite(ctx, storeID); err != nil {
			return err
		}
		if normalized.Currency != "" {
			if err := s.checkQuoteCurrency(ctx, storeID, normalized.Currency); err != nil {
				return err
			}
		}
		q := store.New(s.DB.Conn(ctx))
		v, err := loadView(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		resp, err := s.ensureAndLock(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		if err := checkWritable(ctx, q, resp, v, s.Now()); err != nil {
			return err
		}
		var row store.ProcurementSellerResponseDraft
		if expected == 0 {
			if _, err := q.GetSellerDraft(ctx, resp.ID); err == nil {
				return quote.VersionConflict("the draft was updated", TargetDraft)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("sellerside：讀取草稿：%w", err)
			}
			row, err = q.InsertSellerDraft(ctx, store.InsertSellerDraftParams{SellerResponseID: resp.ID, Payload: payload, Now: s.Now()})
		} else {
			row, err = q.UpdateSellerDraft(ctx, store.UpdateSellerDraftParams{SellerResponseID: resp.ID, Payload: payload, ExpectedVersion: expected, Now: s.Now()})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return quote.VersionConflict("the draft was updated", TargetDraft)
		}
		if isDraftTooLarge(err) {
			return invalid("Draft", "Draft 不得超過 16384 位元組")
		}
		if err != nil {
			return fmt.Errorf("sellerside：寫入草稿：%w", err)
		}
		out = model.SellerDraft{Version: row.Version, UpdatedAt: row.UpdatedAt, Quote: normalized}
		return nil
	})
	return out, err
}
