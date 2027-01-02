package notification

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Announcement = announce.Announcement

type CreateAnnouncementInput = announce.CreateInput

type AnnouncementCursor = announce.Cursor

type AnnouncementPage = announce.Page

func (m *Module) CreateAnnouncement(ctx context.Context, in CreateAnnouncementInput) (Announcement, error) {
	return m.announce.Create(ctx, in)
}

func (m *Module) ListAnnouncements(ctx context.Context, after *AnnouncementCursor, size int32) (AnnouncementPage, error) {
	return m.announce.List(ctx, after, size)
}

type directory struct {
	buyers *buyer.Module
	stores *seller.Module
}

func newDirectory(b *buyer.Module, s *seller.Module) announce.Directory {
	return directory{buyers: b, stores: s}
}

func (d directory) Buyers(ctx context.Context, after ids.BuyerID, limit int) ([]announce.Recipient, error) {
	rows, err := d.buyers.ListLiveAccounts(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]announce.Recipient, len(rows))
	for i, r := range rows {
		out[i] = announce.Recipient{AccountID: r.AccountID, Cursor: r.BuyerID.UUID()}
	}
	return out, nil
}

func (d directory) Stores(ctx context.Context, after ids.StoreID, limit int) ([]announce.Recipient, error) {
	rows, err := d.stores.ListLiveStoreAccounts(ctx, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]announce.Recipient, len(rows))
	for i, r := range rows {
		out[i] = announce.Recipient{AccountID: r.AccountID, StoreID: r.StoreID, Cursor: r.StoreID.UUID()}
	}
	return out, nil
}
