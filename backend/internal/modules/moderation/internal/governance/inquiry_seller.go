package governance

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func ownsInquiry(storeAccountID, accountID ids.AccountID) bool {
	return !accountID.IsZero() && storeAccountID == accountID
}

func (s *Service) ownedInquiry(ctx context.Context, q *store.Queries, accountID ids.AccountID, id ids.CaseInquiryID) (store.ModerationCaseInquiry, error) {
	row, err := q.CaseInquiryByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errInquiryNotFound(ctx)
	}
	if err != nil {
		return row, err
	}
	owner, err := s.d.Stores.StoreStanding(ctx, row.StoreID)
	if err != nil {
		return row, err
	}
	if !ownsInquiry(owner.AccountID, accountID) {
		return store.ModerationCaseInquiry{}, errInquiryNotFound(ctx)
	}
	return row, nil
}

func sellerInquiryBlockText(l uitext.Locale, b sanction.InquiryBlock) uitext.Message {
	switch b {
	case sanction.InquiryBlockWithdrawn:
		return text.InquirySellerReplyUnavailableWithdrawn(l)
	case sanction.InquiryBlockReplied:
		return text.InquirySellerReplyUnavailableReplied(l)
	}
	return uitext.Message{}
}

func sellerReplyBlocked(l uitext.Locale, blocks []sanction.InquiryBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, sellerInquiryBlockText(l, blocks[0]))
}

func sellerInquiries(ctx context.Context, q *store.Queries, rows []store.ModerationCaseInquiry) ([]sanction.SellerInquiry, error) {
	views, err := adminInquiries(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	out := make([]sanction.SellerInquiry, len(views))
	for i, v := range views {
		out[i] = sanction.SellerInquiry{CaseInquiry: v.CaseInquiry, CanReply: len(v.Availability.RecordReply) == 0}
		if r := out[i].Reply; r != nil {
			out[i].AttachmentCount = len(r.Evidence)
			r.Evidence = nil
		}
	}
	return out, nil
}

func (s *Service) AccountInquiries(ctx context.Context, in sanction.AccountInquiryListInput) (sanction.SellerInquiryPage, error) {
	if err := sanction.NonNil(in.AccountID); err != nil {
		return sanction.SellerInquiryPage{}, err
	}
	size, err := inquiryPageSize(in.PageSize)
	if err != nil {
		return sanction.SellerInquiryPage{}, err
	}
	params := store.AccountCaseInquiriesParams{AccountID: in.AccountID.UUID(), PageSize: size + 1}
	if in.State != nil {
		if *in.State != sanction.InquiryStateOpen && *in.State != sanction.InquiryStateReplied && *in.State != sanction.InquiryStateWithdrawn {
			return sanction.SellerInquiryPage{}, apperr.ForUser(apperr.KindInvalidInput, text.InquirySellerListStateInvalid(uitext.LocaleFrom(ctx))).On("State")
		}
		st := string(*in.State)
		params.State = &st
	}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, ids.UUIDPtr(&in.After.ID)
	}
	var page sanction.SellerInquiryPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.AccountCaseInquiries(ctx, params)
		if err != nil {
			return err
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		if page.Items, err = sellerInquiries(ctx, q, rows); err != nil {
			return err
		}
		if more {
			last := page.Items[size-1]
			page.Next = &sanction.InquiryCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		page.PendingReplyCount, err = q.CountAccountOpenCaseInquiries(ctx, in.AccountID.UUID())
		return err
	})
	return page, err
}

func (s *Service) AccountInquiry(ctx context.Context, accountID ids.AccountID, id ids.CaseInquiryID) (sanction.SellerInquiry, error) {
	if err := sanction.NonNil(accountID); err != nil {
		return sanction.SellerInquiry{}, err
	}
	var out sanction.SellerInquiry
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := s.ownedInquiry(ctx, q, accountID, id)
		if err != nil {
			return err
		}
		views, err := sellerInquiries(ctx, q, []store.ModerationCaseInquiry{row})
		if err != nil {
			return err
		}
		out = views[0]
		return nil
	})
	return out, err
}

func (s *Service) ReplyToInquiry(ctx context.Context, in sanction.ReplyToInquiryInput) (sanction.SellerInquiry, error) {
	if err := sanction.NonNil(in.AccountID); err != nil {
		return sanction.SellerInquiry{}, err
	}
	l := uitext.LocaleFrom(ctx)
	body := strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(body); n == 0 || n > sanction.InquiryReplyMaxRunes {
		return sanction.SellerInquiry{}, invalidOn("Body", text.InquirySellerReplyBodyLength(l))
	}
	if err := sanction.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return sanction.SellerInquiry{}, err
	}
	pre, err := s.ownedInquiry(ctx, store.New(s.d.DB.Conn(ctx)), in.AccountID, in.InquiryID)
	if err != nil {
		return sanction.SellerInquiry{}, err
	}
	if err := sellerReplyBlocked(l, toInquiry(pre).Availability().RecordReply); err != nil {
		return sanction.SellerInquiry{}, err
	}
	var out sanction.SellerInquiry
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, c, err := s.lockInquiry(ctx, q, in.InquiryID)
		if err != nil {
			return err
		}
		inquiry := toInquiry(locked)
		if err := sellerReplyBlocked(l, inquiry.Availability().RecordReply); err != nil {
			return err
		}
		now := s.now()
		if _, err := q.ReplyCaseInquiryBySeller(ctx, store.ReplyCaseInquiryBySellerParams{Body: body, Now: now, AccountID: in.AccountID.UUID(), ID: inquiry.ID}); err != nil {
			return err
		}
		evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{AccountID: in.AccountID}, in.EvidenceTokens)
		if err != nil {
			return err
		}
		for i, e := range evidence {
			if err := q.InsertCaseInquiryEvidence(ctx, store.InsertCaseInquiryEvidenceParams{
				InquiryID: inquiry.ID, Position: int32(i), AssetID: e.AssetID, ObjectKey: e.ObjectKey, //nolint:gosec // 位置最多 MaxEvidence
			}); err != nil {
				return err
			}
		}
		if err := s.resume(ctx, q, c, now); err != nil {
			return err
		}
		row, err := q.CaseInquiryByID(ctx, inquiry.ID)
		if err != nil {
			return err
		}
		views, err := sellerInquiries(ctx, q, []store.ModerationCaseInquiry{row})
		if err != nil {
			return err
		}
		out = views[0]
		return nil
	})
	return out, err
}
