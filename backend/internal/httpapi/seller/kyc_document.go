package seller

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/adminfile"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const OwnDocumentRoute = "GET /api/files/seller/kyc/{document}"

func ownDocumentURI(position int) string {
	return "/api/files/seller/kyc/" + strconv.Itoa(position)
}

type OwnDocumentModule interface {
	ReadOwnKYCDocument(context.Context, model.ReadOwnKYCDocumentInput) (model.FileContent, error)
}

type OwnDocuments struct {
	m      OwnDocumentModule
	caller rpc.Caller
	log    *slog.Logger
}

func NewOwnDocuments(m OwnDocumentModule, caller rpc.Caller, log *slog.Logger) *OwnDocuments {
	required.Deps("seller.NewOwnDocuments", map[string]bool{"Logger": log == nil})
	return &OwnDocuments{m: m, caller: caller, log: log}
}

func (h *OwnDocuments) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	accountID, ok := h.accountFile(w, r)
	if !ok {
		return
	}
	position, err := strconv.Atoi(r.PathValue("document"))
	if err != nil || position < 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	content, err := h.m.ReadOwnKYCDocument(r.Context(), model.ReadOwnKYCDocumentInput{AccountID: accountID, Position: position})
	if err != nil {
		adminfile.Failure(w, r, h.log, err, "賣家自己的 KYC 證件")
		return
	}
	adminfile.Write(w, r, h.log, adminfile.Content(content))
}

func (h *OwnDocuments) accountFile(w http.ResponseWriter, r *http.Request) (ids.AccountID, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	p, err := h.caller.Account(r.Context())
	switch {
	case errors.Is(err, rpc.ErrNoPrincipal):
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return ids.AccountID{}, false
	case err != nil && rpc.ConnectError(r.Context(), err).Code() == connect.CodePermissionDenied:
		http.Error(w, "forbidden", http.StatusForbidden)
		return ids.AccountID{}, false
	case err != nil:
		rpc.RecordFrom(r.Context()).Fail(err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return ids.AccountID{}, false
	}
	return p.AccountID, true
}
