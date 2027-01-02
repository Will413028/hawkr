package write

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
	"github.com/Will413028/hawkr/backend/internal/platform/textfilter"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type target struct {
	buyerID ids.BuyerID
	store   seller.Store
}

func (s *Service) Send(ctx context.Context, in model.SendInput) (model.Message, error) {
	l := uitext.LocaleFrom(ctx)
	body, err := s.checkInput(l, &in)
	if err != nil {
		return model.Message{}, err
	}
	t, buyerAccount, err := s.resolve(ctx, l, in)
	if err != nil {
		return model.Message{}, err
	}
	if first, found, err := s.replay(ctx, l, in, t, body); err != nil || found {
		return first, err
	}
	if err := s.guard(ctx, l, in.Sender, t, body); err != nil {
		return model.Message{}, err
	}

	uploader := buyerAccount
	if in.Sender.Kind == model.PartyStore {
		uploader = t.store.AccountID
	}

	var out model.Message
	err = s.inTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		sender := in.Sender.Kind
		if err := q.LockSendRequest(ctx, store.LockSendRequestParams{
			BuyerID: t.buyerID.UUID(), StoreID: t.store.StoreID.UUID(), SenderKind: string(sender), RequestID: in.RequestID,
		}); err != nil {
			return err
		}
		if first, found, err := s.replay(ctx, l, in, t, body); err != nil || found {
			out = first
			return err
		}
		buyerErr := s.d.Buyers.RequireNotClosed(ctx, t.buyerID)
		if buyerErr != nil && apperr.KindOf(buyerErr) != apperr.KindNotFound {
			return buyerErr
		}
		storeErr := s.d.Stores.RequireNotRetired(ctx, t.store.StoreID)
		if storeErr != nil && apperr.KindOf(storeErr) != apperr.KindNotFound {
			return storeErr
		}
		if err := s.closedGuardError(l, buyerErr, storeErr, sender); err != nil {
			return err
		}
		if sender == model.PartyBuyer {
			if err := s.d.Buyers.RequireUnrestricted(ctx, t.buyerID); err != nil {
				return err
			}
		}
		seq, err := q.AllocateSeq(ctx, store.AllocateSeqParams{
			NewID: s.d.NewID(), BuyerID: t.buyerID, StoreID: t.store.StoreID, SenderKind: string(sender),
		})
		if err != nil {
			return err
		}
		now := seq.LastMessageAt.UTC()
		msgID := s.d.NewID()
		p := store.InsertMessageParams{ID: msgID, ConversationID: seq.ID, Seq: seq.LastSeq, SenderKind: string(sender), RequestID: in.RequestID, MessageType: string(in.Type), Now: now}
		if in.Type == model.TypeText {
			p.Content = &body
		} else {
			asset, err := media.ConfirmField(ctx, s.d.Media, media.Uploader{AccountID: uploader}, "StagedToken", in.StagedToken, media.VisibilityPublic)
			if err != nil {
				return err
			}
			p.ImageAssetID, p.ImageObjectKey = &asset.ID, &asset.ObjectKey
		}
		row, err := q.InsertMessage(ctx, p)
		if err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, model.MessageSent{
			EventID: s.d.NewID(), OccurredAt: now, ConversationID: seq.ID, MessageID: msgID, Seq: seq.LastSeq,
			SenderKind: sender, BuyerID: t.buyerID, StoreID: t.store.StoreID,
		}); err != nil {
			return err
		}
		if err := q.Notify(ctx, live.Message(seq.ID, t.buyerID, t.store.StoreID, seq.LastSeq).Encode()); err != nil {
			return err
		}
		out = rows.Message(rows.MessageRow{
			ID: row.ID, ConversationID: row.ConversationID, Seq: row.Seq, SenderKind: row.SenderKind, MessageType: row.MessageType,
			Content: row.Content, ImageAssetID: row.ImageAssetID, ImageObjectKey: row.ImageObjectKey, CreatedAt: row.CreatedAt, ErasedAt: row.ErasedAt,
		})
		return nil
	})
	return out, err
}

func (s *Service) replay(ctx context.Context, l uitext.Locale, in model.SendInput, t target, body string) (model.Message, bool, error) {
	row, err := s.q(ctx).MessageByRequest(ctx, store.MessageByRequestParams{
		BuyerID: t.buyerID, StoreID: t.store.StoreID, SenderKind: string(in.Sender.Kind), RequestID: in.RequestID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Message{}, false, nil
	}
	if err != nil {
		return model.Message{}, false, err
	}
	same := row.MessageType == string(in.Type)
	if same && in.Type == model.TypeText && row.ErasedAt == nil {
		same = row.Content != nil && *row.Content == body
	}
	if !same {
		return model.Message{}, false, apperr.ForUser(apperr.KindInvalidInput, text.ImRequestIdReused(l)).On("RequestID")
	}
	return rows.Message(rows.MessageRow{
		ID: row.ID, ConversationID: row.ConversationID, Seq: row.Seq, SenderKind: row.SenderKind, MessageType: row.MessageType,
		Content: row.Content, ImageAssetID: row.ImageAssetID, ImageObjectKey: row.ImageObjectKey, CreatedAt: row.CreatedAt, ErasedAt: row.ErasedAt, Hidden: row.Hidden,
	}), true, nil
}

func (s *Service) closedGuardError(l uitext.Locale, buyerErr, storeErr error, sender model.PartyKind) error {
	senderErr, receiverErr := storeErr, buyerErr
	if sender == model.PartyBuyer {
		senderErr, receiverErr = buyerErr, storeErr
	}
	if senderErr != nil {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.ImSenderInactive(l))
	}
	if receiverErr != nil {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the receiver account is deleted"), model.ReasonReceiverDeleted)
	}
	return nil
}

func counterpart(k model.PartyKind) model.PartyKind {
	if k == model.PartyBuyer {
		return model.PartyStore
	}
	return model.PartyBuyer
}

func partyID(k model.PartyKind, t target) uuid.UUID {
	if k == model.PartyBuyer {
		return t.buyerID.UUID()
	}
	return t.store.StoreID.UUID()
}

func (s *Service) checkInput(l uitext.Locale, in *model.SendInput) (string, error) {
	if !in.Sender.Kind.Valid() || in.Sender.ID() == uuid.Nil() || (in.Sender.Kind == model.PartyStore && in.Sender.Store == nil) {
		return "", errors.New("im：寄件人身分不完整")
	}
	if !requestid.IsV4(in.RequestID) {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.ImRequestIdInvalid(l)).On("RequestID")
	}
	switch in.Type {
	case model.TypeText:
		if !utf8.ValidString(in.Text) || strings.ContainsRune(in.Text, 0) {
			return "", apperr.ForUser(apperr.KindInvalidInput, text.ImTextInvalid(l)).On("Text")
		}
		body := trimtext.Trim(in.Text)
		if body == "" {
			return "", apperr.ForUser(apperr.KindInvalidInput, text.ImTextRequired(l)).On("Text")
		}
		if utf8.RuneCountInString(body) > model.MaxTextRunes {
			return "", apperr.ForUser(apperr.KindInvalidInput, text.ImTextTooLong(l, text.ImTextTooLongArgs{Max: model.MaxTextRunes})).On("Text")
		}
		return body, nil
	case model.TypeImage:
		in.StagedToken = trimtext.Trim(in.StagedToken)
		if in.StagedToken == "" {
			return "", apperr.ForUser(apperr.KindInvalidInput, text.ImImageTokenRequired(l)).On("StagedToken")
		}
		return "", nil
	}
	return "", apperr.ForUser(apperr.KindInvalidInput, text.ImTypeUnsupported(l)).On("Type")
}

func unavailable(l uitext.Locale, cause error) error {
	return apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.ImIdentityUnavailable(l)), cause)
}

func (s *Service) resolve(ctx context.Context, l uitext.Locale, in model.SendInput) (target, ids.AccountID, error) {
	var buyerID ids.BuyerID
	var storeID ids.StoreID
	existing := in.ConversationID != (uuid.UUID{})
	if existing {
		c, err := s.q(ctx).GetConversation(ctx, in.ConversationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return target{}, ids.AccountID{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(l))
		}
		if err != nil {
			return target{}, ids.AccountID{}, err
		}
		if (in.Sender.Kind == model.PartyBuyer && c.BuyerID != in.Sender.BuyerID) || (in.Sender.Kind == model.PartyStore && c.StoreID != in.Sender.Store.StoreID) {
			return target{}, ids.AccountID{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(l))
		}
		buyerID, storeID = c.BuyerID, c.StoreID
	} else {
		if in.Counterpart.IsZero() {
			return target{}, ids.AccountID{}, apperr.ForUser(apperr.KindInvalidInput, text.ImCounterpartRequired(l)).On("Counterpart")
		}
		var ok bool
		if in.Sender.Kind == model.PartyBuyer {
			buyerID = in.Sender.BuyerID
			storeID, ok = in.Counterpart.Store()
		} else {
			storeID = in.Sender.Store.StoreID
			buyerID, ok = in.Counterpart.Buyer()
		}
		if !ok {
			return target{}, ids.AccountID{}, fmt.Errorf("im：%s 寄件人的對象 %s 種類不對", in.Sender.Kind, in.Counterpart)
		}
	}

	t := target{buyerID: buyerID}
	if in.Sender.Kind == model.PartyStore {
		t.store = *in.Sender.Store
		if !existing {
			if _, err := s.d.Buyers.ProfileByBuyerID(ctx, buyerID); err != nil {
				return target{}, ids.AccountID{}, s.counterpartErr(l, err)
			}
		}
	} else {
		st, err := s.d.Stores.Store(ctx, storeID)
		if err != nil {
			return target{}, ids.AccountID{}, s.counterpartErr(l, err)
		}
		t.store = st
	}
	account, err := s.d.Buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return target{}, ids.AccountID{}, s.counterpartErr(l, err)
	}
	if account == t.store.AccountID {
		return target{}, ids.AccountID{}, model.WithReason(apperr.DeveloperOnly(apperr.KindInvalidInput, "the sender and the receiver are the same account"), model.ReasonSelfMessageNotAllowed)
	}
	if in.Sender.Kind == model.PartyStore && !existing {
		if err := s.requireDealing(ctx, l, t); err != nil {
			return target{}, ids.AccountID{}, err
		}
	}
	return t, account, nil
}

func (s *Service) requireDealing(ctx context.Context, l uitext.Locale, t target) error {
	known, err := s.conversationExists(ctx, t.buyerID, t.store.StoreID)
	if err != nil || known {
		return err
	}
	paid, err := s.d.Orders.PaidOrderBetween(ctx, t.buyerID, t.store.StoreID)
	if err != nil {
		return unavailable(l, err)
	}
	if !paid {
		return s.counterpartErr(l, apperr.DeveloperOnly(apperr.KindNotFound, "the store has never dealt with this buyer"))
	}
	return nil
}

func (s *Service) counterpartErr(l uitext.Locale, err error) error {
	if apperr.KindOf(err) == apperr.KindNotFound {
		return apperr.ForUser(apperr.KindNotFound, text.ImCounterpartNotFound(l))
	}
	return unavailable(l, err)
}

func (s *Service) guard(ctx context.Context, l uitext.Locale, sender model.Party, t target, body string) error {
	var openKnown, open bool
	hasOpenOrder := func() (bool, error) {
		if !openKnown {
			v, err := s.d.Orders.OpenOrderBetween(ctx, t.buyerID, t.store.StoreID)
			if err != nil {
				return false, err
			}
			open, openKnown = v, true
		}
		return open, nil
	}

	if sender.Kind == model.PartyStore && sender.Store.Suspended() {
		v, err := hasOpenOrder()
		if err != nil {
			return unavailable(l, err)
		}
		if !v {
			return model.WithReason(apperr.DeveloperOnly(apperr.KindPermissionDenied, "the seller account is suspended"), model.ReasonSellerSuspended)
		}
	}

	if authErr := seller.Authorize(uitext.LocaleFrom(ctx), t.store, seller.CapChatSend); authErr != nil {
		if apperr.KindOf(authErr) == apperr.KindNotFound {
			inactive, queryErr := s.inactive(ctx, model.PartyStore, t.store.StoreID.UUID())
			if queryErr != nil {
				return unavailable(l, queryErr)
			}
			if inactive {
				return s.closedGuardError(l, nil, authErr, sender.Kind)
			}
			return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the store is closed and cannot receive messages"), model.ReasonStoreClosed)
		}
		return unavailable(l, authErr)
	}

	blocked, err := s.d.Buyers.IsBlockingStore(ctx, t.buyerID, t.store.StoreID)
	if err != nil {
		return unavailable(l, err)
	}
	if !blocked {
		if blocked, err = s.d.Stores.StoreBlocksBuyer(ctx, t.store.StoreID, t.buyerID); err != nil {
			return unavailable(l, err)
		}
	}
	if blocked {
		v, err := hasOpenOrder()
		if err != nil {
			return unavailable(l, err)
		}
		if !v {
			return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the conversation is blocked"), model.ReasonChatBlocked)
		}
	}

	receiver := counterpart(sender.Kind)
	gone, err := s.inactive(ctx, receiver, partyID(receiver, t))
	if err != nil {
		return err
	}
	if gone {
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the receiver account is deleted"), model.ReasonReceiverDeleted)
	}

	if body != "" {
		if hit, _ := textfilter.Check(body); hit {
			return model.WithReason(apperr.ForUser(apperr.KindInvalidInput, text.ImModerationRejected(l)).On("Text"), model.ReasonModerationRejected)
		}
	}
	return nil
}
