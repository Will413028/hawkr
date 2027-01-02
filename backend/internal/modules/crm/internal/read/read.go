package read

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Deps struct {
	DB     *db.DB
	Stores Stores
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) authorize(ctx context.Context, storeID ids.StoreID, notFound func(context.Context) error) error {
	st, err := s.d.Stores.Store(ctx, storeID)
	if err == nil {
		err = seller.Authorize(uitext.LocaleFrom(ctx), st, model.RequiredCapability)
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return notFound(ctx)
	}
	return err
}

func customerNotFound(ctx context.Context) error {
	return model.WithReason(apperr.ForUser(apperr.KindNotFound, text.CrmCustomerNotFound(uitext.LocaleFrom(ctx))), model.ReasonCustomerNotFound)
}

func tagNotFound(ctx context.Context) error {
	return model.WithReason(apperr.ForUser(apperr.KindNotFound, text.CrmTagNotFound(uitext.LocaleFrom(ctx))), model.ReasonTagNotFound)
}

func pageSize(size int32) int32 {
	switch {
	case size <= 0:
		return model.DefaultPageSize
	case size > model.MaxPageSize:
		return model.MaxPageSize
	}
	return size
}

type row = store.GetCustomerRow

func toCustomer(storeID ids.StoreID, r row) model.Customer {
	return model.Customer{
		StoreID: storeID, BuyerID: ids.From[ids.BuyerID](r.BuyerID), Type: model.CustomerType(r.CustomerType),
		TotalSpent: r.TotalSpent, Currency: r.Currency, OrderCount: r.OrderCount, FirstOrderAt: r.FirstOrderAt, Tags: []model.Tag{},
	}
}

func (s *Service) ListCustomers(ctx context.Context, in model.CustomerListInput) (model.CustomerPage, error) {
	if in.StoreID.IsZero() {
		return model.CustomerPage{}, fmt.Errorf("crm：店家 %s 不可為空", in.StoreID)
	}
	if !in.Sort.Valid() {
		return model.CustomerPage{}, fmt.Errorf("crm：未知的排序欄位 %d", in.Sort)
	}
	if err := s.authorize(ctx, in.StoreID, customerNotFound); err != nil {
		return model.CustomerPage{}, err
	}
	var typ *string
	if in.Type != nil {
		if !in.Type.Valid() {
			return model.CustomerPage{}, apperr.ForUser(apperr.KindInvalidInput, text.CrmCustomerTypeInvalid(uitext.LocaleFrom(ctx))).On("CustomerType")
		}
		v := string(*in.Type)
		typ = &v
	}
	if in.After != nil && in.After.BuyerID.IsZero() {
		return model.CustomerPage{}, fmt.Errorf("crm：游標的 buyer_id %s 不可為空", in.After.BuyerID)
	}
	n := pageSize(in.Size)
	rows, err := s.list(ctx, in, typ, n+1)
	if err != nil {
		return model.CustomerPage{}, err
	}
	var next *model.CustomerCursor
	if len(rows) > int(n) {
		rows = rows[:n]
		last := rows[n-1]
		next = &model.CustomerCursor{BuyerID: ids.From[ids.BuyerID](last.BuyerID)}
		switch in.Sort {
		case model.SortTotalSpent:
			next.Number = last.TotalSpent
		case model.SortOrderCount:
			next.Number = int64(last.OrderCount)
		case model.SortFirstOrderAt:
			next.At = last.FirstOrderAt
		}
	}
	page := model.CustomerPage{Customers: make([]model.Customer, len(rows)), Next: next}
	buyerIDs := make([]ids.BuyerID, len(rows))
	index := make(map[ids.BuyerID]int, len(rows))
	for i, r := range rows {
		page.Customers[i] = toCustomer(in.StoreID, r)
		buyerIDs[i] = ids.From[ids.BuyerID](r.BuyerID)
		index[buyerIDs[i]] = i
	}
	if len(rows) == 0 {
		return page, nil
	}
	tags, err := s.q(ctx).ListCustomerTags(ctx, store.ListCustomerTagsParams{StoreID: in.StoreID, BuyerIds: ids.UUIDs(buyerIDs)})
	if err != nil {
		return model.CustomerPage{}, err
	}
	for _, t := range tags {
		i := index[t.BuyerID]
		page.Customers[i].Tags = append(page.Customers[i].Tags, model.Tag{ID: t.ID, Name: t.Name})
	}
	return page, nil
}

func (s *Service) list(ctx context.Context, in model.CustomerListInput, typ *string, limit int32) ([]row, error) {
	q := s.q(ctx)
	var afterBuyer *uuid.UUID
	var afterNum *int64
	var afterAt *time.Time
	if in.After != nil {
		b := in.After.BuyerID.UUID()
		afterBuyer = &b
		afterNum = &in.After.Number
		afterAt = &in.After.At
	}
	switch in.Sort {
	case model.SortTotalSpent:
		if in.Desc {
			rs, err := q.ListCustomersBySpentDesc(ctx, store.ListCustomersBySpentDescParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterNum, AfterBuyer: afterBuyer, MaxRows: limit})
			return convert(rs, err, func(r store.ListCustomersBySpentDescRow) row { return row(r) })
		}
		rs, err := q.ListCustomersBySpentAsc(ctx, store.ListCustomersBySpentAscParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterNum, AfterBuyer: afterBuyer, MaxRows: limit})
		return convert(rs, err, func(r store.ListCustomersBySpentAscRow) row { return row(r) })
	case model.SortOrderCount:
		if in.Desc {
			rs, err := q.ListCustomersByOrdersDesc(ctx, store.ListCustomersByOrdersDescParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterNum, AfterBuyer: afterBuyer, MaxRows: limit})
			return convert(rs, err, func(r store.ListCustomersByOrdersDescRow) row { return row(r) })
		}
		rs, err := q.ListCustomersByOrdersAsc(ctx, store.ListCustomersByOrdersAscParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterNum, AfterBuyer: afterBuyer, MaxRows: limit})
		return convert(rs, err, func(r store.ListCustomersByOrdersAscRow) row { return row(r) })
	case model.SortFirstOrderAt:
		if in.Desc {
			rs, err := q.ListCustomersByFirstOrderDesc(ctx, store.ListCustomersByFirstOrderDescParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterAt, AfterBuyer: afterBuyer, MaxRows: limit})
			return convert(rs, err, func(r store.ListCustomersByFirstOrderDescRow) row { return row(r) })
		}
		rs, err := q.ListCustomersByFirstOrderAsc(ctx, store.ListCustomersByFirstOrderAscParams{StoreID: in.StoreID.UUID(), CustomerType: typ, TagID: ids.UUIDPtr(in.TagID), AfterKey: afterAt, AfterBuyer: afterBuyer, MaxRows: limit})
		return convert(rs, err, func(r store.ListCustomersByFirstOrderAscRow) row { return row(r) })
	}
	return nil, fmt.Errorf("crm：未知的排序欄位 %d", in.Sort)
}

func convert[R any](rs []R, err error, f func(R) row) ([]row, error) {
	if err != nil {
		return nil, err
	}
	out := make([]row, len(rs))
	for i, r := range rs {
		out[i] = f(r)
	}
	return out, nil
}

func (s *Service) GetCustomer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (model.Customer, error) {
	if storeID.IsZero() || buyerID.IsZero() {
		return model.Customer{}, fmt.Errorf("crm：店家 %s 或買家 %s 不可為空", storeID, buyerID)
	}
	if err := s.authorize(ctx, storeID, customerNotFound); err != nil {
		return model.Customer{}, err
	}
	q := s.q(ctx)
	r, err := q.GetCustomer(ctx, store.GetCustomerParams{StoreID: storeID.UUID(), BuyerID: buyerID.UUID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Customer{}, customerNotFound(ctx)
	}
	if err != nil {
		return model.Customer{}, err
	}
	c := toCustomer(storeID, row(r))
	tags, err := q.ListCustomerTags(ctx, store.ListCustomerTagsParams{StoreID: storeID, BuyerIds: []uuid.UUID{buyerID.UUID()}})
	if err != nil {
		return model.Customer{}, err
	}
	for _, t := range tags {
		c.Tags = append(c.Tags, model.Tag{ID: t.ID, Name: t.Name})
	}
	return c, nil
}

func (s *Service) CustomersAmong(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	if storeID.IsZero() {
		return nil, fmt.Errorf("crm：店家 %s 不可為空", storeID)
	}
	if len(buyerIDs) > model.MaxBuyerIDs {
		return nil, fmt.Errorf("crm：買家 %d 位超過上限 %d", len(buyerIDs), model.MaxBuyerIDs)
	}
	for _, id := range buyerIDs {
		if id.IsZero() {
			return nil, fmt.Errorf("crm：買家 %s 不可為空", id)
		}
	}
	if err := s.authorize(ctx, storeID, customerNotFound); err != nil {
		return nil, err
	}
	out := make(map[ids.BuyerID]bool, len(buyerIDs))
	if len(buyerIDs) == 0 {
		return out, nil
	}
	customers, err := s.q(ctx).ListCustomerBuyerIDs(ctx, store.ListCustomerBuyerIDsParams{StoreID: storeID.UUID(), BuyerIds: ids.UUIDs(buyerIDs)})
	if err != nil {
		return nil, err
	}
	for _, id := range customers {
		out[ids.From[ids.BuyerID](id)] = true
	}
	return out, nil
}

func (s *Service) ListTags(ctx context.Context, storeID ids.StoreID) ([]model.Tag, error) {
	if storeID.IsZero() {
		return nil, fmt.Errorf("crm：店家 %s 不可為空", storeID)
	}
	if err := s.authorize(ctx, storeID, tagNotFound); err != nil {
		return nil, err
	}
	rs, err := s.q(ctx).ListTags(ctx, storeID)
	if err != nil {
		return nil, err
	}
	out := make([]model.Tag, len(rs))
	for i, r := range rs {
		out[i] = model.Tag{ID: r.ID, Name: r.Name}
	}
	return out, nil
}

func (s *Service) VIPStatuses(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error) {
	if len(storeIDs) == 0 {
		return map[ids.StoreID]bool{}, nil
	}
	if buyerID.IsZero() {
		return nil, fmt.Errorf("crm：買家 %s 不可為空", buyerID)
	}
	invalid := apperr.ForUser(apperr.KindInvalidInput, text.CrmStoreIdsInvalid(uitext.LocaleFrom(ctx), text.CrmStoreIdsInvalidArgs{Max: model.MaxStoreIDs})).On("StoreIDs")
	if len(storeIDs) > model.MaxStoreIDs {
		return nil, invalid
	}
	out := make(map[ids.StoreID]bool, len(storeIDs))
	for _, id := range storeIDs {
		if id.IsZero() {
			return nil, invalid
		}
		out[id] = false
	}
	vip, err := s.q(ctx).ListVIPStores(ctx, store.ListVIPStoresParams{BuyerID: buyerID, StoreIds: ids.UUIDs(storeIDs)})
	if err != nil {
		return nil, err
	}
	for _, id := range vip {
		out[id] = true
	}
	return out, nil
}
