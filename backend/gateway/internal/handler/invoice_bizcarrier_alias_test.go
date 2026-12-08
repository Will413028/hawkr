package handler

import (
	"net/http"
	"testing"

	rsp "github.com/Will413028/hawkr/gateway/internal/response"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/gin-gonic/gin"
)

func TestBypass01_ImportAlias(t *testing.T) {
	w := runProbe(t, func(h *Holder) gin.HandlerFunc {
		return func(c *gin.Context) {
			resp, err := h.Invoice.HealthCheckProviderAccountForAdmin(c.Request.Context(),
				&pb.HealthCheckProviderAccountForAdminRequest{ActorAccountId: 1, StoreId: "2685914682"})
			if err != nil {
				rsp.GrpcErr(c, "invoice", err)
				return
			}
			rsp.OK(c, convInvSellerProviderAccountData(resp.GetData()))
		}
	})
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200；body=%s", w.Code, w.Body.String())
	}
	assertNotSwallowed(t, w)
}
