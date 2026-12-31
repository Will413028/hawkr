package httpapi

import (
	"slices"
	"strings"

	commonv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const (
	RefusedNotFound         = "not_found"
	RefusedPermissionDenied = "permission_denied"
	RefusedByState          = "by_state"
	RefusedInvalidProof     = "invalid_credential"
	RefusedSilentlyIgnored  = "silently_ignored"
	RefusedInvalidReference = "invalid_reference"
	RefusedUnavailable      = "unavailable"
)

var refusalNames = map[refusal]string{
	refusalNotFound:          RefusedNotFound,
	refusalPermissionDenied:  RefusedPermissionDenied,
	refusalByState:           RefusedByState,
	refusalInvalidCredential: RefusedInvalidProof,
	refusalSilentlyIgnored:   RefusedSilentlyIgnored,
	refusalInvalidReference:  RefusedInvalidReference,
	refusalUnavailable:       RefusedUnavailable,
}

var identifiesSomeone = []relation{relationOwned, relationParticipant, relationCounterparty, relationCredential}

type RefusalField struct {
	Procedure string
	Field     string
	Refusal   string
}

func RefusalFields() []RefusalField {
	var out []RefusalField
	add := func(name, path string, f field) {
		if slices.Contains(identifiesSomeone, f.relation) {
			out = append(out, RefusalField{Procedure: name, Field: path, Refusal: refusalNames[f.refusal]})
		}
	}
	for name, p := range customerProcedures {
		for path, f := range p.fields {
			add(name, path, f)
		}
		for path, bySubject := range p.subjects {
			for kind, f := range bySubject {
				add(name, path+"#"+commonv1alpha1.SubjectKind_name[int32(kind)], f)
			}
		}
	}
	for _, route := range fileRoutes(Deps{Ordering: &ordering.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Media: &media.Module{}}) {
		if route.customer == nil {
			continue
		}
		for path, f := range route.customer.fields {
			add(route.pattern, path, f)
		}
	}
	slices.SortFunc(out, func(a, b RefusalField) int {
		return strings.Compare(a.Procedure+" "+a.Field, b.Procedure+" "+b.Field)
	})
	return out
}
