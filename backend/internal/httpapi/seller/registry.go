package seller

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (h *App) LookupBusinessRegistration(ctx context.Context, req *connect.Request[pb.LookupBusinessRegistrationRequest]) (*connect.Response[pb.LookupBusinessRegistrationResponse], error) {
	taxID, ok := model.NormalizeTaxID(req.Msg.GetTaxId())
	if !ok {
		return nil, rpc.UserFieldError("tax_id", text.SellerTaxIdInvalid(uitext.LocaleFrom(ctx)))
	}
	reg, found, err := h.m.LookupBusinessRegistration(ctx, taxID)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return connect.NewResponse(&pb.LookupBusinessRegistrationResponse{}), nil
	}
	out := &pb.BusinessRegistration{
		TaxId: reg.TaxID, Name: reg.Name, Address: reg.Address, OrganizationType: reg.OrganizationType,
	}
	if reg.Postal != nil {
		out.PostalAddress = postal.ToProto(*reg.Postal)
	}
	if !reg.SetupDate.IsZero() {
		out.SetupDate = &date.Date{Year: int32(reg.SetupDate.Year()), Month: int32(reg.SetupDate.Month()), Day: int32(reg.SetupDate.Day())} //nolint:gosec // time.Time 的日曆欄位在 Date 的範圍內
	}
	return connect.NewResponse(&pb.LookupBusinessRegistrationResponse{Registration: out}), nil
}
