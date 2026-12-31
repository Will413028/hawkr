package httpapi

import (
	"slices"
	"strings"

	commonv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
)

const (
	RefusedNotFound         = "not_found"
	RefusedPermissionDenied = "permission_denied"
	RefusedByState          = "by_state"
	RefusedInvalidProof     = "invalid_credential"
	RefusedSilentlyIgnored  = "silently_ignored"
	RefusedInvalidReference = "invalid_reference"
	RefusedUnavailable      = "unavailable"
	RefusedStaleRevision    = "stale_revision"
)

var refusalNames = map[refusal]string{
	refusalNotFound:          RefusedNotFound,
	refusalPermissionDenied:  RefusedPermissionDenied,
	refusalByState:           RefusedByState,
	refusalInvalidCredential: RefusedInvalidProof,
	refusalSilentlyIgnored:   RefusedSilentlyIgnored,
	refusalInvalidReference:  RefusedInvalidReference,
	refusalUnavailable:       RefusedUnavailable,
	refusalStaleRevision:     RefusedStaleRevision,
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
	for pattern, d := range customerFileRoutes {
		for path, f := range d.fields {
			add(pattern, path, f)
		}
	}
	slices.SortFunc(out, func(a, b RefusalField) int {
		return strings.Compare(a.Procedure+" "+a.Field, b.Procedure+" "+b.Field)
	})
	return out
}
