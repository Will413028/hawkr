package read

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Stores interface {
	StoresBlockingBuyer(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error)
	BuyersBlockedByStore(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error)
}

type Deps struct {
	DB     *db.DB
	Stores Stores
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func pageSize(size int32) int32 {
	switch {
	case size <= 0:
		return model.DefaultPageSize
	case size > model.MaxPageSize:
		return model.MaxPageSize
	}
	return size
}

func (s *Service) authorized(ctx context.Context, id uuid.UUID, p model.Party) (store.ImConversation, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return store.ImConversation{}, err
	}
	c, err := s.q(ctx).GetConversation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ImConversation{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return store.ImConversation{}, err
	}
	if (p.Kind == model.PartyBuyer && c.BuyerID != p.BuyerID) || (p.Kind == model.PartyStore && c.StoreID != p.Store.StoreID) {
		return store.ImConversation{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	return c, nil
}

func (s *Service) ListConversations(ctx context.Context, p model.Party, after *model.Cursor, size int32) (model.ConversationPage, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return model.ConversationPage{}, err
	}
	n := pageSize(size)
	var afterAt *time.Time
	var afterID *uuid.UUID
	if after != nil {
		afterAt = &after.At
		afterID = &after.ID
	}
	var items []model.Conversation
	if p.Kind == model.PartyBuyer {
		rs, err := s.q(ctx).ListConversationsBuyer(ctx, store.ListConversationsBuyerParams{BuyerID: p.BuyerID, AfterAt: afterAt, AfterID: afterID, MaxRows: n + 1})
		if err != nil {
			return model.ConversationPage{}, err
		}
		for _, r := range rs {
			items = append(items, conversation(r.ID, r.BuyerID, r.StoreID, r.LastSeq, r.ReadSeq, r.LastMessageAt, r.SenderKind, r.MessageType, r.Content, r.ErasedAt != nil || r.AuthorGone, r.Hidden, r.PeerReadSeq))
		}
	} else {
		rs, err := s.q(ctx).ListConversationsStore(ctx, store.ListConversationsStoreParams{StoreID: p.Store.StoreID, AfterAt: afterAt, AfterID: afterID, MaxRows: n + 1})
		if err != nil {
			return model.ConversationPage{}, err
		}
		for _, r := range rs {
			items = append(items, conversation(r.ID, r.BuyerID, r.StoreID, r.LastSeq, r.ReadSeq, r.LastMessageAt, r.SenderKind, r.MessageType, r.Content, r.ErasedAt != nil || r.AuthorGone, r.Hidden, r.PeerReadSeq))
		}
	}
	page := model.ConversationPage{Items: items}
	if len(items) > int(n) {
		page.Items = items[:n]
		last := page.Items[n-1]
		page.Next = &model.Cursor{At: last.LastMessageAt, ID: last.ID}
	}
	return page, nil
}

func (s *Service) StoreConversationByBuyer(ctx context.Context, p model.Party, buyerID ids.BuyerID) (model.Conversation, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return model.Conversation{}, err
	}
	if p.Kind != model.PartyStore {
		return model.Conversation{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	r, err := s.q(ctx).GetConversationStoreBuyer(ctx, store.GetConversationStoreBuyerParams{StoreID: p.Store.StoreID, BuyerID: buyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Conversation{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.Conversation{}, err
	}
	return conversation(r.ID, r.BuyerID, r.StoreID, r.LastSeq, r.ReadSeq, r.LastMessageAt, r.SenderKind, r.MessageType, r.Content, r.ErasedAt != nil || r.AuthorGone, r.Hidden, r.PeerReadSeq), nil
}

func conversation(id uuid.UUID, buyerID ids.BuyerID, storeID ids.StoreID, lastSeq, readSeq int64, at time.Time, senderKind, msgType string, content *string, erased, hidden bool, peerReadSeq int64) model.Conversation {
	return model.Conversation{
		ID: id, BuyerID: buyerID, StoreID: storeID, LastSeq: lastSeq, Unread: lastSeq - readSeq, LastMessageAt: at,
		Preview: rows.PreviewOf(senderKind, msgType, content, erased, hidden), PeerReadSeq: peerReadSeq,
	}
}

func (s *Service) ListMessages(ctx context.Context, conversationID uuid.UUID, p model.Party, beforeSeq int64, size int32) (model.MessagePage, error) {
	c, err := s.authorized(ctx, conversationID, p)
	if err != nil {
		return model.MessagePage{}, err
	}
	n := pageSize(size)
	rs, err := s.q(ctx).ListMessagesBefore(ctx, store.ListMessagesBeforeParams{ConversationID: conversationID, BeforeSeq: beforeSeq, MaxRows: n + 1})
	if err != nil {
		return model.MessagePage{}, err
	}
	return withPeer(page(rows.Before(rs), n), c, p), nil
}

func (s *Service) MessagesAfter(ctx context.Context, conversationID uuid.UUID, p model.Party, afterSeq int64, size int32) (model.MessagePage, error) {
	c, err := s.authorized(ctx, conversationID, p)
	if err != nil {
		return model.MessagePage{}, err
	}
	n := pageSize(size)
	rs, err := s.q(ctx).ListMessagesAfter(ctx, store.ListMessagesAfterParams{ConversationID: conversationID, AfterSeq: afterSeq, MaxRows: n + 1})
	if err != nil {
		return model.MessagePage{}, err
	}
	return withPeer(page(rows.After(rs), n), c, p), nil
}

func withPeer(pg model.MessagePage, c store.ImConversation, p model.Party) model.MessagePage {
	pg.PeerReadSeq = c.StoreLastReadSeq
	if p.Kind == model.PartyStore {
		pg.PeerReadSeq = c.BuyerLastReadSeq
	}
	return pg
}

func page(items []model.Message, n int32) model.MessagePage {
	if len(items) > int(n) {
		return model.MessagePage{Items: items[:n], HasMore: true}
	}
	return model.MessagePage{Items: items}
}

func (s *Service) UnreadTotal(ctx context.Context, p model.Party) (int64, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return 0, err
	}
	if p.Kind == model.PartyBuyer {
		return s.q(ctx).UnreadTotalBuyer(ctx, p.BuyerID)
	}
	return s.q(ctx).UnreadTotalStore(ctx, p.Store.StoreID)
}

func (s *Service) MessageForRelay(ctx context.Context, id uuid.UUID) (model.RelayMessage, error) {
	r, err := s.q(ctx).GetMessageForRelay(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RelayMessage{}, apperr.ForUser(apperr.KindNotFound, text.ImMessageNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.RelayMessage{}, err
	}
	m := rows.Message(rows.MessageRow{
		ID: r.ID, ConversationID: r.ConversationID, Seq: r.Seq, SenderKind: r.SenderKind, MessageType: r.MessageType, Content: r.Content,
		ImageAssetID: r.ImageAssetID, ImageObjectKey: r.ImageObjectKey, CreatedAt: r.CreatedAt, ErasedAt: r.ErasedAt, Hidden: r.Hidden, AuthorGone: r.AuthorGone,
	})
	return model.RelayMessage{
		Message: m, BuyerID: r.BuyerID, StoreID: r.StoreID, ReceiverInactive: r.ReceiverInactive,
		Preview: rows.PreviewOf(r.SenderKind, r.MessageType, r.Content, r.ErasedAt != nil || r.AuthorGone, r.Hidden),
	}, nil
}

func (s *Service) ActiveSince(ctx context.Context, p model.Party, since time.Time, limit int) ([]uuid.UUID, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return nil, err
	}
	if p.Kind == model.PartyBuyer {
		return s.q(ctx).ActiveConversationIDsBuyer(ctx, store.ActiveConversationIDsBuyerParams{BuyerID: p.BuyerID, Since: since, MaxRows: int64(limit)})
	}
	return s.q(ctx).ActiveConversationIDsStore(ctx, store.ActiveConversationIDsStoreParams{StoreID: p.Store.StoreID, Since: since, MaxRows: int64(limit)})
}

func (s *Service) Presence(ctx context.Context, p model.Party, conversationIDs []uuid.UUID) ([]model.PresenceState, error) {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return nil, err
	}
	if len(conversationIDs) > model.MaxPresenceConversations {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.ImPresenceTooMany(uitext.LocaleFrom(ctx))).On("ConversationIDs")
	}
	if len(conversationIDs) == 0 {
		return []model.PresenceState{}, nil
	}
	callerKind, callerID := string(model.PartyBuyer), p.BuyerID.UUID()
	if p.Kind == model.PartyStore {
		callerKind, callerID = string(model.PartyStore), p.Store.StoreID.UUID()
	}
	rs, err := s.q(ctx).PresenceForParty(ctx, store.PresenceForPartyParams{Kind: callerKind, PartyID: callerID, Ids: conversationIDs})
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]store.PresenceForPartyRow, len(rs))
	for _, r := range rs {
		byID[r.ID] = r
	}
	for _, id := range conversationIDs {
		if _, ok := byID[id]; !ok {
			return nil, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
		}
	}
	var blocked map[uuid.UUID]bool
	if p.Kind == model.PartyBuyer {
		var stores map[ids.StoreID]bool
		stores, err = s.d.Stores.StoresBlockingBuyer(ctx, p.BuyerID, distinct(rs, func(r store.PresenceForPartyRow) ids.StoreID { return r.StoreID }))
		blocked = make(map[uuid.UUID]bool, len(stores))
		for id, isBlocked := range stores {
			blocked[id.UUID()] = isBlocked
		}
	} else {
		var buyers map[ids.BuyerID]bool
		buyers, err = s.d.Stores.BuyersBlockedByStore(ctx, p.Store.StoreID, distinct(rs, func(r store.PresenceForPartyRow) ids.BuyerID { return r.BuyerID }))
		blocked = make(map[uuid.UUID]bool, len(buyers))
		for id, isBlocked := range buyers {
			blocked[id.UUID()] = isBlocked
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.PresenceState, len(conversationIDs))
	for i, id := range conversationIDs {
		r := byID[id]
		peerID := r.StoreID.UUID()
		if p.Kind == model.PartyStore {
			peerID = r.BuyerID.UUID()
		}
		out[i] = model.PresenceState{ConversationID: id, Online: r.PeerOnline && !r.PeerInactive && !r.BuyerBlocksStore && !blocked[peerID]}
	}
	return out, nil
}

func distinct[I comparable](rs []store.PresenceForPartyRow, id func(store.PresenceForPartyRow) I) []I {
	seen := make(map[I]bool, len(rs))
	out := make([]I, 0, len(rs))
	for _, r := range rs {
		if v := id(r); !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) MessageForReport(ctx context.Context, messageID uuid.UUID, reporter model.Party, window int) (model.ReportedMessage, error) {
	if err := reporter.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return model.ReportedMessage{}, err
	}
	if window < 0 {
		return model.ReportedMessage{}, errors.New("im：前後文的則數不能是負數")
	}
	notFound := apperr.ForUser(apperr.KindNotFound, text.ImMessageNotFound(uitext.LocaleFrom(ctx)))
	rs, err := s.q(ctx).MessagesForReport(ctx, store.MessagesForReportParams{MessageID: messageID, Radius: int64(window)})
	if err != nil {
		return model.ReportedMessage{}, err
	}
	var out model.ReportedMessage
	found := false
	for _, r := range rs {
		if (reporter.Kind == model.PartyBuyer && r.BuyerID != reporter.BuyerID) || (reporter.Kind == model.PartyStore && r.StoreID != reporter.Store.StoreID) {
			return model.ReportedMessage{}, notFound
		}
		m := model.ReportedChatMessage{
			ID: r.ID, Seq: r.Seq, SenderKind: model.PartyKind(r.SenderKind), Type: model.MessageType(r.MessageType), CreatedAt: r.CreatedAt,
			Hidden: r.Hidden, Erased: r.ErasedAt != nil || r.AuthorGone,
		}
		m.SenderID = r.BuyerID.UUID()
		if m.SenderKind == model.PartyStore {
			m.SenderID = r.StoreID.UUID()
		}
		if !m.Hidden && !m.Erased {
			if r.Content != nil {
				m.Text = *r.Content
			}
			if r.ImageAssetID != nil {
				m.AssetID = r.ImageAssetID.String()
			}
		}
		if r.IsTarget {
			found = true
			if m.Hidden || m.Erased {
				return model.ReportedMessage{}, notFound
			}
			out.ConversationID, out.BuyerID, out.StoreID, out.Message = r.ConversationID, r.BuyerID, r.StoreID, m
			continue
		}
		out.Context = append(out.Context, m)
	}
	if !found {
		return model.ReportedMessage{}, notFound
	}
	return out, nil
}

func (s *Service) ConversationParties(ctx context.Context, conversationID uuid.UUID) (model.ConversationParties, error) {
	r, err := s.q(ctx).ConversationParties(ctx, conversationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ConversationParties{}, apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.ConversationParties{}, err
	}
	return model.ConversationParties{ConversationID: r.ConversationID, BuyerID: r.BuyerID, StoreID: r.StoreID}, nil
}

func (s *Service) MessageParties(ctx context.Context, messageID uuid.UUID) (model.ConversationParties, error) {
	r, err := s.q(ctx).MessageParties(ctx, messageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ConversationParties{}, apperr.ForUser(apperr.KindNotFound, text.ImMessageNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.ConversationParties{}, err
	}
	return model.ConversationParties{ConversationID: r.ConversationID, BuyerID: r.BuyerID, StoreID: r.StoreID}, nil
}

func (s *Service) ContentPreviews(ctx context.Context, messageIDs []uuid.UUID) ([]model.ContentPreview, error) {
	found, err := s.q(ctx).MessageContentsByIDs(ctx, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("im：讀取訊息內容：%w", err)
	}
	out := make([]model.ContentPreview, len(found))
	for i, r := range found {
		out[i] = model.ContentPreview{ContentID: r.ID, StoreID: r.StoreID, Body: r.Body}
	}
	return out, nil
}
