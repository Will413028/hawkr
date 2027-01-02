package read

import (
	"context"
	"errors"
	"math"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
	scanBatch       = 100
)

type Deps struct {
	DB         *db.DB
	Qualify    *qualify.Service
	StoreFacts qualify.StoreFacts
	Now        func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type VoucherCursor struct {
	At time.Time
	ID ids.VoucherID
}

func (c *VoucherCursor) args() (*time.Time, *uuid.UUID) {
	if c == nil {
		return nil, nil
	}
	return &c.At, ids.UUIDPtr(&c.ID)
}

type CampaignCursor struct {
	At time.Time
	ID ids.CampaignID
}

func (c *CampaignCursor) args() (*time.Time, *uuid.UUID) {
	if c == nil {
		return nil, nil
	}
	return &c.At, ids.UUIDPtr(&c.ID)
}

func size(n int32) int {
	switch {
	case n <= 0:
		return DefaultPageSize
	case n > MaxPageSize:
		return MaxPageSize
	}
	return int(n)
}

func rowLimit(want int) int32 { return int32(want + 1) } //nolint:gosec // want 最多 MaxPageSize

type StoreAmount struct {
	StoreID ids.StoreID
	Amount  int64
}

type Checkout struct {
	OrderCurrency string
	Stores        []StoreAmount
	Members       model.MemberStores
}

func (co Checkout) shares() []qualify.OrderShare {
	out := make([]qualify.OrderShare, len(co.Stores))
	for i, st := range co.Stores {
		out[i] = qualify.OrderShare{StoreID: st.StoreID, Amount: st.Amount}
	}
	return out
}

type VoucherView struct {
	Voucher           model.Voucher
	Campaign          model.Campaign
	Expired           bool
	EstimatedDiscount int64
}

type VoucherListInput struct {
	BuyerID  ids.BuyerID
	Statuses []model.VoucherStatus
	Checkout *Checkout
	Size     int32
	After    *VoucherCursor
}

type VoucherPage struct {
	Vouchers []VoucherView
	Next     *VoucherCursor
}

func (s *Service) ListVouchers(ctx context.Context, in VoucherListInput) (VoucherPage, error) {
	if in.BuyerID.IsZero() {
		return VoucherPage{}, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	statuses := make([]string, 0, len(in.Statuses))
	for _, st := range in.Statuses {
		statuses = append(statuses, string(st))
	}
	if in.Checkout != nil {
		statuses = []string{string(model.VoucherAvailable)}
	}
	want := size(in.Size)
	now := s.d.Now()
	qualifier := s.d.Qualify.PerRequest()
	var out VoucherPage
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		after := in.After
		for {
			at, id := after.args()
			batch, err := q.ListBuyerVouchers(ctx, store.ListBuyerVouchersParams{
				BuyerID: in.BuyerID, Statuses: statuses, AfterCreatedAt: at, AfterID: id, MaxRows: scanBatch})
			if err != nil {
				return err
			}
			campaigns, err := s.campaigns(ctx, q, batch)
			if err != nil {
				return err
			}
			orderNosByLockKey, err := s.voucherOrderNos(ctx, q, batch)
			if err != nil {
				return err
			}
			for _, row := range batch {
				v := rows.Voucher(row)
				if v.LockKey != "" {
					v.OrderNos = orderNosByLockKey[v.LockKey]
				}
				c := campaigns[v.CampaignID]
				view := VoucherView{Voucher: v, Campaign: c, Expired: c.Expired(now)}
				if in.Checkout != nil {
					discount, ok, err := usable(ctx, qualifier, c, in.BuyerID, *in.Checkout, now)
					if err != nil {
						return err
					}
					if !ok {
						continue
					}
					view.EstimatedDiscount = discount
				}
				if len(out.Vouchers) == want {
					last := out.Vouchers[len(out.Vouchers)-1].Voucher
					out.Next = &VoucherCursor{At: last.CreatedAt, ID: last.ID}
					return nil
				}
				out.Vouchers = append(out.Vouchers, view)
			}
			if len(batch) < scanBatch {
				return nil
			}
			last := batch[len(batch)-1]
			after = &VoucherCursor{At: last.CreatedAt, ID: last.ID}
		}
	})
	return out, err
}

func (s *Service) campaigns(ctx context.Context, q *store.Queries, vs []store.CouponCouponVoucher) (map[ids.CampaignID]model.Campaign, error) {
	campaignIDs := make([]ids.CampaignID, 0, len(vs))
	for _, v := range vs {
		campaignIDs = append(campaignIDs, v.CampaignID)
	}
	out := make(map[ids.CampaignID]model.Campaign, len(campaignIDs))
	if len(campaignIDs) == 0 {
		return out, nil
	}
	cs, err := q.ListCampaignsByIDs(ctx, ids.UUIDs(campaignIDs))
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		out[c.ID] = rows.Campaign(c)
	}
	return out, nil
}

func (s *Service) voucherOrderNos(ctx context.Context, q *store.Queries, vs []store.CouponCouponVoucher) (map[string][]string, error) {
	keys := make([]string, 0, len(vs))
	seen := make(map[string]struct{}, len(vs))
	for _, v := range vs {
		if v.LockKey == nil {
			continue
		}
		if _, ok := seen[*v.LockKey]; ok {
			continue
		}
		seen[*v.LockKey] = struct{}{}
		keys = append(keys, *v.LockKey)
	}
	out := make(map[string][]string, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := q.ListVoucherOrdersByLockKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.LockKey] = append(out[r.LockKey], r.OrderNo)
	}
	return out, nil
}

func usable(ctx context.Context, qualifier *qualify.Service, c model.Campaign, buyerID ids.BuyerID, co Checkout, now time.Time) (int64, bool, error) {
	discount, _, err := qualifier.Offer(ctx, c, buyerID, co.Members, now, co.OrderCurrency, co.shares())
	if err != nil {
		return 0, false, rejection(err)
	}
	return discount, true, nil
}

func rejection(err error) error {
	if model.ReasonOf(err) != "" {
		return nil
	}
	return err
}

type ClaimableInput struct {
	BuyerID ids.BuyerID
	StoreID ids.StoreID
	Size    int32
	After   *CampaignCursor
	Members model.MemberStores
}

type CampaignPage struct {
	Campaigns []model.Campaign
	Next      *CampaignCursor
}

func (s *Service) ListClaimable(ctx context.Context, in ClaimableInput) (CampaignPage, error) {
	var storeID *ids.StoreID
	if !in.StoreID.IsZero() {
		storeID = &in.StoreID
	}
	want := size(in.Size)
	now := s.d.Now()
	qualifier := s.d.Qualify.PerRequest()
	var out CampaignPage
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		after := in.After
		for {
			at, id := after.args()
			batch, err := q.ListClaimCandidates(ctx, store.ListClaimCandidatesParams{
				StoreID: ids.UUIDPtr(storeID), BuyerID: in.BuyerID, Now: now, AfterCreatedAt: at, AfterID: id, MaxRows: scanBatch})
			if err != nil {
				return err
			}
			for _, row := range batch {
				c := rows.Campaign(row)
				if err := qualifier.Check(ctx, c, in.BuyerID, in.Members, now); err != nil {
					if rejection(err) != nil {
						return err
					}
					continue
				}
				if len(out.Campaigns) == want {
					last := out.Campaigns[len(out.Campaigns)-1]
					out.Next = &CampaignCursor{At: last.CreatedAt, ID: last.ID}
					return nil
				}
				out.Campaigns = append(out.Campaigns, c)
			}
			if len(batch) < scanBatch {
				return nil
			}
			last := batch[len(batch)-1]
			after = &CampaignCursor{At: last.CreatedAt, ID: last.ID}
		}
	})
	return out, err
}

type SellerListInput struct {
	StoreID ids.StoreID
	Status  model.CampaignStatus
	Size    int32
	After   *CampaignCursor
}

type SellerCampaignPage struct {
	Campaigns     []SellerCampaign
	Next          *CampaignCursor
	MaxActive     int32
	CurrentActive int32
}

type SellerCampaign struct {
	Campaign model.Campaign
	Expired  bool
}

func (s *Service) ListSellerCampaigns(ctx context.Context, in SellerListInput) (SellerCampaignPage, error) {
	if in.StoreID.IsZero() {
		return SellerCampaignPage{}, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	var status *string
	if in.Status != "" {
		v := string(in.Status)
		status = &v
	}
	want := size(in.Size)
	now := s.d.Now()
	var out SellerCampaignPage
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		at, id := in.After.args()
		batch, err := q.ListSellerCampaigns(ctx, store.ListSellerCampaignsParams{
			StoreID: &in.StoreID, Status: status, AfterCreatedAt: at, AfterID: id, MaxRows: rowLimit(want)})
		if err != nil {
			return err
		}
		for i, row := range batch {
			if i == want {
				last := out.Campaigns[len(out.Campaigns)-1].Campaign
				out.Next = &CampaignCursor{At: last.CreatedAt, ID: last.ID}
				break
			}
			c := rows.Campaign(row)
			out.Campaigns = append(out.Campaigns, SellerCampaign{Campaign: c, Expired: c.Expired(now)})
		}
		out.MaxActive, err = s.quota(ctx, q, in.StoreID)
		if err != nil {
			return err
		}
		n, err := q.CountActiveSellerCampaigns(ctx, store.CountActiveSellerCampaignsParams{StoreID: &in.StoreID, Now: now})
		out.CurrentActive = int32(min(n, math.MaxInt32)) //nolint:gosec // 夾在 int32 範圍內
		return err
	})
	return out, err
}

func (s *Service) quota(ctx context.Context, q *store.Queries, storeID ids.StoreID) (int32, error) {
	n, err := q.GetSellerQuota(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.DefaultSellerQuota, nil
	}
	return n, err
}

func (s *Service) GetSellerQuota(ctx context.Context, storeID ids.StoreID) (int32, error) {
	if storeID.IsZero() {
		return 0, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	_, err := qualify.RequireStoreExists(ctx, s.d.StoreFacts, storeID)
	if err != nil {
		return 0, err
	}
	return s.quota(ctx, s.q(ctx), storeID)
}

type CampaignDetail struct {
	SellerCampaign
	TargetBuyers []ids.BuyerID
	Available    int32
	Locked       int32
	Redeemed     int32
	Voided       int32
}

func (s *Service) GetSellerCampaign(ctx context.Context, storeID ids.StoreID, id ids.CampaignID) (CampaignDetail, error) {
	if storeID.IsZero() {
		return CampaignDetail{}, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	return s.detail(ctx, id, func(c model.Campaign) bool {
		return c.IssuerStoreID == nil || *c.IssuerStoreID != storeID
	})
}

func (s *Service) GetCampaign(ctx context.Context, id ids.CampaignID) (CampaignDetail, error) {
	return s.detail(ctx, id, func(model.Campaign) bool { return false })
}

func (s *Service) detail(ctx context.Context, id ids.CampaignID, hidden func(model.Campaign) bool) (CampaignDetail, error) {
	var out CampaignDetail
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := q.GetCampaign(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if err != nil {
			return err
		}
		c := rows.Campaign(row)
		if hidden(c) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		out.SellerCampaign = SellerCampaign{Campaign: c, Expired: c.Expired(s.d.Now())}
		if out.TargetBuyers, err = q.ListTargetBuyers(ctx, id); err != nil {
			return err
		}
		counts, err := q.CountCampaignVouchers(ctx, id)
		if err != nil {
			return err
		}
		for _, n := range counts {
			switch model.VoucherStatus(n.Status) {
			case model.VoucherAvailable:
				out.Available = n.N
			case model.VoucherLocked:
				out.Locked = n.N
			case model.VoucherRedeemed:
				out.Redeemed = n.N
			case model.VoucherVoided:
				out.Voided = n.N
			}
		}
		return nil
	})
	return out, err
}

type AdminListInput struct {
	Status       model.CampaignStatus
	PlatformOnly bool
	StoreID      ids.StoreID
	Size         int32
	After        *CampaignCursor
}

type AdminCampaignPage struct {
	Campaigns []SellerCampaign
	Next      *CampaignCursor
}

func (s *Service) ListCampaigns(ctx context.Context, in AdminListInput) (AdminCampaignPage, error) {
	if in.PlatformOnly && !in.StoreID.IsZero() {
		return AdminCampaignPage{}, model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	p := store.ListAdminCampaignsParams{MaxRows: rowLimit(size(in.Size))}
	if in.Status != "" {
		p.Status = rows.Ptr(string(in.Status))
	}
	switch {
	case in.PlatformOnly:
		p.IssuerType = rows.Ptr("ADMIN")
	case !in.StoreID.IsZero():
		p.IssuerType = rows.Ptr("SELLER")
		p.IssuerStoreID = ids.UUIDPtr(rows.Ptr(in.StoreID))
	}
	p.AfterCreatedAt, p.AfterID = in.After.args()
	want := size(in.Size)
	now := s.d.Now()
	var out AdminCampaignPage
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		batch, err := s.q(ctx).ListAdminCampaigns(ctx, p)
		if err != nil {
			return err
		}
		for i, row := range batch {
			if i == want {
				last := out.Campaigns[len(out.Campaigns)-1].Campaign
				out.Next = &CampaignCursor{At: last.CreatedAt, ID: last.ID}
				break
			}
			c := rows.Campaign(row)
			out.Campaigns = append(out.Campaigns, SellerCampaign{Expired: c.Expired(now), Campaign: c})
		}
		return nil
	})
	return out, err
}

func (s *Service) GetVoucher(ctx context.Context, buyerID ids.BuyerID, id ids.VoucherID) (VoucherView, error) {
	if buyerID.IsZero() {
		return VoucherView{}, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	var out VoucherView
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		vrow, err := q.GetVoucher(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && vrow.BuyerID != buyerID) {
			return model.NotFound(ctx, model.ReasonVoucherNotFound)
		}
		if err != nil {
			return err
		}
		crow, err := q.GetCampaign(ctx, vrow.CampaignID)
		if err != nil {
			return err
		}
		c := rows.Campaign(crow)
		v := rows.Voucher(vrow)
		if vrow.LockKey != nil {
			orders, err := q.ListVoucherOrdersByLockKey(ctx, *vrow.LockKey)
			if err != nil {
				return err
			}
			if len(orders) > 0 {
				v.OrderNos = make([]string, len(orders))
				for i, o := range orders {
					v.OrderNos[i] = o.OrderNo
				}
			}
		}
		out = VoucherView{Voucher: v, Campaign: c, Expired: c.Expired(s.d.Now())}
		return nil
	})
	return out, err
}
