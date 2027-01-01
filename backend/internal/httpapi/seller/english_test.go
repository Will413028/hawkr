package seller

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"unicode"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestLookupBusinessRegistrationRejectsABadTaxIDInEnglish(t *testing.T) {
	app := mustApp(t, &lookupModule{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	mux := http.NewServeMux()
	mux.Handle(sellerv1alpha1connect.NewSellerAppServiceHandler(app, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)))))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)})
		mux.ServeHTTP(w, r.WithContext(context.WithValue(ctx, storeKey{}, currentStore())))
	}))
	t.Cleanup(srv.Close)
	client := sellerv1alpha1connect.NewSellerAppServiceClient(srv.Client(), srv.URL)
	req := connect.NewRequest(&pb.LookupBusinessRegistrationRequest{TaxId: "123"})
	req.Header().Set("Accept-Language", "en")
	_, err := client.LookupBusinessRegistration(context.Background(), req)
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
	want := text.SellerTaxIdInvalid(uitext.EN).String()
	var got []string
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.LocalizedMessage:
			got = append(got, m.GetMessage())
		case *errdetails.BadRequest:
			for _, f := range m.GetFieldViolations() {
				got = append(got, f.GetLocalizedMessage().GetMessage())
			}
		}
	}
	if len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("句子 = %q，預期整個錯誤與欄位都是 %q", got, want)
	}
	for _, r := range want {
		if unicode.Is(unicode.Han, r) {
			t.Fatalf("英文句含漢字：%q", want)
		}
	}
}
