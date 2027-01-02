package crm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1/crmv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reads interface {
	ListCustomers(ctx context.Context, in crm.CustomerListInput) (crm.CustomerPage, error)
	GetCustomer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (crm.Customer, error)
	ListTags(ctx context.Context, storeID ids.StoreID) ([]crm.Tag, error)
}

type Writes interface {
	SetCustomerType(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, t crm.CustomerType) (crm.Customer, error)
	CreateTag(ctx context.Context, storeID ids.StoreID, name string) (crm.Tag, error)
	RenameTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID, name string) (crm.Tag, error)
	DeleteTag(ctx context.Context, storeID ids.StoreID, tagID ids.CustomerTagID) error
	AddCustomerTags(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, names []string) (crm.Customer, error)
	RemoveCustomerTag(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID, tagID ids.CustomerTagID) (crm.Customer, error)
}

type Buyers interface {
	BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]buyer.Display, error)
}

type App struct {
	reads    Reads
	writes   Writes
	buyers   Buyers
	caller   rpc.Caller
	images   rpc.Images
	log      *slog.Logger
	reasonOf func(error) crm.Reason
}

var _ crmv1connect.CrmAppServiceHandler = (*App)(nil)

func NewApp(reads Reads, writes Writes, buyers Buyers, caller rpc.Caller, images rpc.Images, log *slog.Logger) (*App, error) {
	return newApp(declarations, reads, writes, buyers, caller, images, log)
}

func newApp(table map[string]rpc.SellerAccess, reads Reads, writes Writes, buyers Buyers, caller rpc.Caller, images rpc.Images, log *slog.Logger) (*App, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/crm：需要 logger")
	case reads == nil || writes == nil:
		return nil, fmt.Errorf("httpapi/crm：需要 Reads 與 Writes")
	case buyers == nil:
		return nil, fmt.Errorf("httpapi/crm：需要 Buyers")
	}
	if err := rpc.CheckSellerDeclarations("httpapi/crm", table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{reads: reads, writes: writes, buyers: buyers, caller: caller, images: images, log: log, reasonOf: crm.ReasonOf}, nil
}

func (h *App) ownStore(ctx context.Context, storeID ids.StoreID) error {
	st, err := h.caller.Store(ctx)
	if err != nil {
		return err
	}
	if st.StoreID != storeID {
		return apperr.ForUser(apperr.KindPermissionDenied, text.CommonNotYourStore(uitext.LocaleFrom(ctx)))
	}
	return nil
}

var reasons = map[crm.Reason]apperr.Reason{
	crm.ReasonTagNameTaken:     apperr.ReasonCrmTagNameTaken,
	crm.ReasonStoreTagLimit:    apperr.ReasonCrmStoreTagLimit,
	crm.ReasonCustomerTagLimit: apperr.ReasonCrmCustomerTagLimit,
}

func (h *App) failure(err error, paths rpc.FieldPaths) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if r, ok := reasons[h.reasonOf(err)]; ok && errors.As(err, &ae) {
		_ = ae.WithReason(r)
	}
	return rpc.WithFieldPaths(err, paths)
}

var (
	listPaths    = rpc.FieldPaths{"CustomerType": "type"}
	updatePaths  = rpc.FieldPaths{"CustomerType": "customer.type"}
	createPaths  = rpc.FieldPaths{"Name": "name"}
	renamePaths  = rpc.FieldPaths{"Name": "tag.name"}
	addTagsPaths = rpc.FieldPaths{"Names[]": "tag_names[]"}
	noFieldPaths = rpc.FieldPaths{}
)

type cursor struct {
	Number  int64       `json:"n"`
	At      time.Time   `json:"a"`
	BuyerID ids.BuyerID `json:"b"`
}

func (c cursor) Valid() bool { return !c.BuyerID.IsZero() }

func decodeCursor(scope, token string) (*crm.CustomerCursor, error) {
	c, err := rpc.ValidCursor[cursor](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	return &crm.CustomerCursor{Number: c.Number, At: c.At, BuyerID: c.BuyerID}, nil
}

func nextToken(scope string, next *crm.CustomerCursor) string {
	if next == nil {
		return ""
	}
	return rpc.TokenFor(scope, cursor{Number: next.Number, At: next.At, BuyerID: next.BuyerID})
}

func sortOf(s pb.CustomerSort) (crm.SortBy, error) {
	switch s {
	case pb.CustomerSort_CUSTOMER_SORT_UNSPECIFIED, pb.CustomerSort_CUSTOMER_SORT_FIRST_ORDER_TIME:
		return crm.SortFirstOrderAt, nil
	case pb.CustomerSort_CUSTOMER_SORT_TOTAL_SPENT:
		return crm.SortTotalSpent, nil
	case pb.CustomerSort_CUSTOMER_SORT_ORDER_COUNT:
		return crm.SortOrderCount, nil
	}
	return 0, rpc.DeveloperFieldError("sort", "sort is not a known sort field")
}

func pageSize(n int32) (int32, error) {
	if n < 0 {
		return 0, rpc.DeveloperFieldError("page_size", "page_size must not be negative")
	}
	return n, nil
}

func lists(mask *fieldmaskpb.FieldMask, field string) bool {
	return slices.ContainsFunc(mask.GetPaths(), func(p string) bool { return p == field || p == "*" })
}

func (h *App) ListCustomers(ctx context.Context, req *connect.Request[pb.ListCustomersRequest]) (*connect.Response[pb.ListCustomersResponse], error) {
	msg := req.Msg
	const procedure = crmv1connect.CrmAppServiceListCustomersProcedure
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	size, err := pageSize(msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	in := crm.CustomerListInput{StoreID: storeID, Desc: msg.GetDescending(), Size: size}
	typeKey, tagKey := "", ""
	if msg.Type != nil {
		t := rpc.EnumFromProto[crm.CustomerType](msg.GetType())
		if !t.Valid() {
			return nil, rpc.DeveloperFieldError("type", "type must be NORMAL or VIP")
		}
		in.Type, typeKey = &t, string(t)
	}
	if msg.TagId != nil {
		id, err := rpc.ParseEntityUUID[ids.CustomerTagID]("tag_id", msg.GetTagId())
		if err != nil {
			return nil, err
		}
		in.TagID, tagKey = &id, id.String()
	}
	if in.Sort, err = sortOf(msg.GetSort()); err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(procedure, storeID.String(), typeKey, tagKey, strconv.Itoa(int(in.Sort)), strconv.FormatBool(in.Desc))
	if in.After, err = decodeCursor(scope, msg.GetPageToken()); err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	page, err := h.reads.ListCustomers(ctx, in)
	if err != nil {
		return nil, h.failure(err, listPaths)
	}
	customers, err := h.toCustomers(ctx, page.Customers)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ListCustomersResponse{Customers: customers, NextPageToken: nextToken(scope, page.Next)}), nil
}

func (h *App) GetCustomer(ctx context.Context, req *connect.Request[pb.GetCustomerRequest]) (*connect.Response[pb.GetCustomerResponse], error) {
	storeID, buyerID, err := h.customerKey(ctx, req.Msg.GetStoreId(), req.Msg.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	c, err := h.reads.GetCustomer(ctx, storeID, buyerID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	out, err := h.customer(ctx, c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetCustomerResponse{Customer: out}), nil
}

func (h *App) UpdateCustomer(ctx context.Context, req *connect.Request[pb.UpdateCustomerRequest]) (*connect.Response[pb.UpdateCustomerResponse], error) {
	msg := req.Msg
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	c := msg.GetCustomer()
	if c == nil {
		return nil, rpc.DeveloperFieldError("customer", "customer is required")
	}
	buyerID, err := rpc.ParseEntityID[ids.BuyerID]("customer.buyer_id", c.GetBuyerId())
	if err != nil {
		return nil, err
	}
	if !lists(msg.GetUpdateMask(), "type") {
		return nil, rpc.DeveloperFieldError("update_mask", "update_mask must list type (the only field that can be changed)")
	}
	merged := &pb.Customer{}
	if err := rpc.ApplyUpdateMask(merged, c, msg.GetUpdateMask()); err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	written, err := h.writes.SetCustomerType(ctx, storeID, buyerID, rpc.EnumFromProto[crm.CustomerType](merged.GetType()))
	if err != nil {
		return nil, h.failure(err, updatePaths)
	}
	out, err := h.customer(ctx, written)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpdateCustomerResponse{Customer: out}), nil
}

func (h *App) CreateTag(ctx context.Context, req *connect.Request[pb.CreateTagRequest]) (*connect.Response[pb.CreateTagResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	t, err := h.writes.CreateTag(ctx, storeID, req.Msg.GetName())
	if err != nil {
		return nil, h.failure(err, createPaths)
	}
	return connect.NewResponse(&pb.CreateTagResponse{Tag: toTag(t)}), nil
}

func (h *App) ListTags(ctx context.Context, req *connect.Request[pb.ListTagsRequest]) (*connect.Response[pb.ListTagsResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	tags, err := h.reads.ListTags(ctx, storeID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	return connect.NewResponse(&pb.ListTagsResponse{Tags: toTags(tags)}), nil
}

func (h *App) UpdateTag(ctx context.Context, req *connect.Request[pb.UpdateTagRequest]) (*connect.Response[pb.UpdateTagResponse], error) {
	msg := req.Msg
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	t := msg.GetTag()
	if t == nil {
		return nil, rpc.DeveloperFieldError("tag", "tag is required")
	}
	id, err := rpc.ParseEntityUUID[ids.CustomerTagID]("tag.id", t.GetId())
	if err != nil {
		return nil, err
	}
	if !lists(msg.GetUpdateMask(), "name") {
		return nil, rpc.DeveloperFieldError("update_mask", "update_mask must list name (the only field that can be changed)")
	}
	merged := &pb.Tag{}
	if err := rpc.ApplyUpdateMask(merged, t, msg.GetUpdateMask()); err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	written, err := h.writes.RenameTag(ctx, storeID, id, merged.GetName())
	if err != nil {
		return nil, h.failure(err, renamePaths)
	}
	return connect.NewResponse(&pb.UpdateTagResponse{Tag: toTag(written)}), nil
}

func (h *App) DeleteTag(ctx context.Context, req *connect.Request[pb.DeleteTagRequest]) (*connect.Response[pb.DeleteTagResponse], error) {
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CustomerTagID]("tag_id", req.Msg.GetTagId())
	if err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	if err := h.writes.DeleteTag(ctx, storeID, id); err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	return connect.NewResponse(&pb.DeleteTagResponse{}), nil
}

func (h *App) AddCustomerTags(ctx context.Context, req *connect.Request[pb.AddCustomerTagsRequest]) (*connect.Response[pb.AddCustomerTagsResponse], error) {
	msg := req.Msg
	storeID, buyerID, err := h.customerKey(ctx, msg.GetStoreId(), msg.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	written, err := h.writes.AddCustomerTags(ctx, storeID, buyerID, msg.GetTagNames())
	if err != nil {
		return nil, h.failure(err, addTagsPaths)
	}
	c, err := h.customer(ctx, written)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.AddCustomerTagsResponse{Customer: c}), nil
}

func (h *App) RemoveCustomerTag(ctx context.Context, req *connect.Request[pb.RemoveCustomerTagRequest]) (*connect.Response[pb.RemoveCustomerTagResponse], error) {
	msg := req.Msg
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	buyerID, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	tagID, err := rpc.ParseEntityUUID[ids.CustomerTagID]("tag_id", msg.GetTagId())
	if err != nil {
		return nil, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return nil, err
	}
	written, err := h.writes.RemoveCustomerTag(ctx, storeID, buyerID, tagID)
	if err != nil {
		return nil, h.failure(err, noFieldPaths)
	}
	c, err := h.customer(ctx, written)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RemoveCustomerTagResponse{Customer: c}), nil
}

func (h *App) customerKey(ctx context.Context, rawStoreID, rawBuyerID, buyerField string) (storeID ids.StoreID, buyerID ids.BuyerID, err error) {
	if storeID, err = rpc.ParseEntityID[ids.StoreID]("store_id", rawStoreID); err != nil {
		return ids.StoreID{}, ids.BuyerID{}, err
	}
	if buyerID, err = rpc.ParseEntityID[ids.BuyerID](buyerField, rawBuyerID); err != nil {
		return ids.StoreID{}, ids.BuyerID{}, err
	}
	if err := h.ownStore(ctx, storeID); err != nil {
		return ids.StoreID{}, ids.BuyerID{}, err
	}
	return storeID, buyerID, nil
}

func (h *App) customer(ctx context.Context, c crm.Customer) (*pb.Customer, error) {
	out, err := h.toCustomers(ctx, []crm.Customer{c})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func toTag(t crm.Tag) *pb.Tag { return &pb.Tag{Id: t.ID.String(), Name: t.Name} }

func toTags(in []crm.Tag) []*pb.Tag {
	out := make([]*pb.Tag, len(in))
	for i, t := range in {
		out[i] = toTag(t)
	}
	return out
}

func (h *App) toCustomers(ctx context.Context, in []crm.Customer) ([]*pb.Customer, error) {
	buyerIDs := make([]ids.BuyerID, 0, len(in))
	for _, c := range in {
		if !slices.Contains(buyerIDs, c.BuyerID) {
			buyerIDs = append(buyerIDs, c.BuyerID)
		}
	}
	displays := make(map[ids.BuyerID]buyer.Display, len(buyerIDs))
	for start := 0; start < len(buyerIDs); start += buyer.MaxBatchSize {
		rows, err := h.buyers.BatchDisplay(ctx, buyerIDs[start:min(start+buyer.MaxBatchSize, len(buyerIDs))])
		if err != nil {
			return nil, err
		}
		for _, d := range rows {
			displays[d.BuyerID] = d
		}
	}
	out := make([]*pb.Customer, len(in))
	for i, c := range in {
		v, err := h.toCustomer(c, displays[c.BuyerID])
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (h *App) toCustomer(c crm.Customer, d buyer.Display) (*pb.Customer, error) {
	typ := rpc.EnumToProto[pb.CustomerType](c.Type)
	if typ == pb.CustomerType_CUSTOMER_TYPE_UNSPECIFIED {
		return nil, fmt.Errorf("httpapi/crm：客戶 %s 的分類 %q 不在契約的列舉", c.BuyerID, c.Type)
	}
	display := &pb.CustomerDisplay{Deleted: d.BuyerID.IsZero() || d.Deleted}
	if !display.Deleted {
		display.Nickname = d.DisplayName
		if d.Avatar != nil {
			if err := rpc.ObjectKey(*d.Avatar); err != nil {
				return nil, err
			}
			display.Avatar = h.images.Image(*d.Avatar)
		}
	}
	amounts := rpc.NewAmounts(c.Currency)
	out := &pb.Customer{
		BuyerId:        c.BuyerID.String(),
		Display:        display,
		Type:           typ,
		TotalSpent:     amounts.Of(c.TotalSpent),
		OrderCount:     c.OrderCount,
		FirstOrderTime: timestamppb.New(c.FirstOrderAt),
		Tags:           toTags(c.Tags),
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
