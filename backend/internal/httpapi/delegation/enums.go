package delegation

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1alpha1"
	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

var AuditActionDeclarations = map[dpb.AuditAction]moddelegation.AuditAction{
	dpb.AuditAction_AUDIT_ACTION_STOREFRONT_UPDATE:       moddelegation.AuditStorefrontUpdate,
	dpb.AuditAction_AUDIT_ACTION_STOREFRONT_LOGO_UPDATE:  moddelegation.AuditStorefrontLogoUpdate,
	dpb.AuditAction_AUDIT_ACTION_STOREFRONT_COVER_UPDATE: moddelegation.AuditStorefrontCoverUpdate,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_CREATE:          moddelegation.AuditProductCreate,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_UPDATE:          moddelegation.AuditProductUpdate,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_PUBLISH:         moddelegation.AuditProductPublish,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_UNPUBLISH:       moddelegation.AuditProductUnpublish,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_BATCH_UNPUBLISH: moddelegation.AuditProductBatchUnpublish,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_DELETE:          moddelegation.AuditProductDelete,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_STOCK_ADJUST:    moddelegation.AuditProductStockAdjust,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_STOCK_SET:       moddelegation.AuditProductStockSet,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_DRAFT:           moddelegation.AuditProductDraft,
	dpb.AuditAction_AUDIT_ACTION_POST_CREATE:             moddelegation.AuditPostCreate,
	dpb.AuditAction_AUDIT_ACTION_POST_UPDATE:             moddelegation.AuditPostUpdate,
	dpb.AuditAction_AUDIT_ACTION_POST_PUBLISH:            moddelegation.AuditPostPublish,
	dpb.AuditAction_AUDIT_ACTION_POST_UNPUBLISH:          moddelegation.AuditPostUnpublish,
	dpb.AuditAction_AUDIT_ACTION_POST_SCHEDULE:           moddelegation.AuditPostSchedule,
	dpb.AuditAction_AUDIT_ACTION_ORDER_PII_REVEAL:        moddelegation.AuditOrderPIIReveal,
	dpb.AuditAction_AUDIT_ACTION_STOREFRONT_READ:         moddelegation.AuditStorefrontRead,
	dpb.AuditAction_AUDIT_ACTION_PRODUCT_READ:            moddelegation.AuditProductRead,
	dpb.AuditAction_AUDIT_ACTION_POST_READ:               moddelegation.AuditPostRead,
	dpb.AuditAction_AUDIT_ACTION_ORDER_READ:              moddelegation.AuditOrderRead,
	dpb.AuditAction_AUDIT_ACTION_AUDIT_CORRECTION:        moddelegation.AuditCorrection,
	dpb.AuditAction_AUDIT_ACTION_MEDIA_UPLOAD:            moddelegation.AuditMediaUpload,
}

var CapabilityDeclarations = map[dpb.Capability]moddelegation.Capability{
	dpb.Capability_CAPABILITY_STOREFRONT_READ:  moddelegation.CapabilityStorefrontRead,
	dpb.Capability_CAPABILITY_STOREFRONT_WRITE: moddelegation.CapabilityStorefrontWrite,
	dpb.Capability_CAPABILITY_PRODUCTS_READ:    moddelegation.CapabilityProductsRead,
	dpb.Capability_CAPABILITY_PRODUCTS_WRITE:   moddelegation.CapabilityProductsWrite,
	dpb.Capability_CAPABILITY_PRODUCTS_PUBLISH: moddelegation.CapabilityProductsPublish,
	dpb.Capability_CAPABILITY_PRODUCTS_DELETE:  moddelegation.CapabilityProductsDelete,
	dpb.Capability_CAPABILITY_POSTS_READ:       moddelegation.CapabilityPostsRead,
	dpb.Capability_CAPABILITY_POSTS_WRITE:      moddelegation.CapabilityPostsWrite,
	dpb.Capability_CAPABILITY_POSTS_PUBLISH:    moddelegation.CapabilityPostsPublish,
	dpb.Capability_CAPABILITY_ORDERS_READ:      moddelegation.CapabilityOrdersRead,
	dpb.Capability_CAPABILITY_MEDIA_UPLOAD:     moddelegation.CapabilityMediaUpload,
}

func auditActionToProto(a moddelegation.AuditAction) dpb.AuditAction {
	for p, s := range AuditActionDeclarations {
		if s == a {
			return p
		}
	}
	return dpb.AuditAction_AUDIT_ACTION_UNSPECIFIED
}

func auditActionFromProto(a dpb.AuditAction) moddelegation.AuditAction {
	return AuditActionDeclarations[a]
}

func capabilityToProto(c moddelegation.Capability) dpb.Capability {
	for p, s := range CapabilityDeclarations {
		if s == c {
			return p
		}
	}
	return dpb.Capability_CAPABILITY_UNSPECIFIED
}

func capabilityFromProto(c dpb.Capability) moddelegation.Capability {
	return CapabilityDeclarations[c]
}

func capabilitiesToProto(cs []moddelegation.Capability) []dpb.Capability {
	out := make([]dpb.Capability, len(cs))
	for i, c := range cs {
		out[i] = capabilityToProto(c)
	}
	return out
}

func capabilitiesFromProto(cs []dpb.Capability) []moddelegation.Capability {
	out := make([]moddelegation.Capability, len(cs))
	for i, c := range cs {
		out[i] = capabilityFromProto(c)
	}
	return out
}

type ConstraintSource interface {
	ConstraintValues(ctx context.Context, names ...string) (map[string][]string, error)
}

type storedCheck struct {
	constraint string
	enum       string
	stored     func() []string
}

func strs[T ~string](in []T) func() []string {
	return func() []string {
		out := make([]string, len(in))
		for i, v := range in {
			out[i] = string(v)
		}
		slices.Sort(out)
		return out
	}
}

func actionCodes() []string {
	out := make([]string, 0, len(AuditActionDeclarations))
	for _, s := range AuditActionDeclarations {
		out = append(out, string(s))
	}
	slices.Sort(out)
	return out
}

func capabilityCodes() []string {
	out := make([]string, 0, len(CapabilityDeclarations))
	for _, s := range CapabilityDeclarations {
		out = append(out, string(s))
	}
	slices.Sort(out)
	return out
}

var storedChecks = []storedCheck{
	{"admin_operation_audit_logs_action_check", "AuditAction", actionCodes},
	{"admin_operation_audit_logs_capability_check", "Capability", capabilityCodes},
	{"delegated_operation_sessions_capabilities_check", "Capability", capabilityCodes},
	{"seller_delegation_authorizations_capabilities_check", "Capability", capabilityCodes},
	{"admin_operation_audit_logs_resource_type_check", "AuditResourceType", strs(moddelegation.AuditResourceTypes())},
	{"admin_operation_audit_logs_result_check", "AuditResult", strs(moddelegation.AuditResults())},
	{"admin_operation_audit_logs_risk_level_check", "RiskLevel", strs(moddelegation.RiskLevels())},
	{"admin_operation_audit_logs_origin_check", "AuditOrigin", strs(moddelegation.AuditOrigins())},
	{"delegated_operation_sessions_reason_code_check", "DelegationReason", strs(moddelegation.DelegationReasons())},
	{"seller_delegation_authorizations_source_check", "AuthorizationSource", strs(moddelegation.AuthorizationSources())},
	{"delegation_authorization_audit_logs_action_check", "AuthorizationAction", strs(moddelegation.AuthorizationActions())},
}

var preflightDenials = []moddelegation.DelegationDenial{
	moddelegation.DenialAdminNotAllowlisted, moddelegation.DenialStoreNotDelegable, moddelegation.DenialAuthorizationNotFound,
	moddelegation.DenialAuthorizationRevoked, moddelegation.DenialCapabilityDenied, moddelegation.DenialStoreNotOperable,
	moddelegation.DenialStoreClosed, moddelegation.DenialActorBusy, moddelegation.DenialStoreBusy,
}

func preflightDenialCodes() []string {
	out := make([]string, len(preflightDenials))
	for i, d := range preflightDenials {
		out[i] = d.Code()
	}
	return out
}

func preflightDenialToProto(d moddelegation.DelegationDenial) adminpb.PreflightDenial {
	return rpc.EnumToProto[adminpb.PreflightDenial](d.Code())
}

func StoredConstraints() []string {
	out := make([]string, len(storedChecks))
	for i, c := range storedChecks {
		out[i] = c.constraint
	}
	return out
}

func CheckEnums() error {
	var problems []string
	problems = append(problems, declarationProblems("AuditAction", dpb.AuditAction(0).Descriptor(), len(AuditActionDeclarations), func(n int32) (string, bool) {
		s, ok := AuditActionDeclarations[dpb.AuditAction(n)]
		return string(s), ok
	}, func(name string) string { return name }, strs(moddelegation.AuditActions())())...)
	problems = append(problems, declarationProblems("Capability", dpb.Capability(0).Descriptor(), len(CapabilityDeclarations), func(n int32) (string, bool) {
		s, ok := CapabilityDeclarations[dpb.Capability(n)]
		return string(s), ok
	}, func(name string) string { return strings.Replace(strings.ToLower(name), "_", ".", 1) }, strs(moddelegation.Capabilities())())...)
	problems = append(problems, rpc.EnumMismatches[dpb.AuditResourceType](moddelegation.AuditResourceTypes())...)
	problems = append(problems, rpc.EnumMismatches[dpb.AuditResult](moddelegation.AuditResults())...)
	problems = append(problems, rpc.EnumMismatches[dpb.RiskLevel](moddelegation.RiskLevels())...)
	problems = append(problems, rpc.EnumMismatches[dpb.DelegationReason](moddelegation.DelegationReasons())...)
	problems = append(problems, rpc.EnumMismatches[dpb.DelegationStatus]([]moddelegation.DelegationStatus{moddelegation.DelegationActive, moddelegation.DelegationExpired, moddelegation.DelegationRevoked})...)
	problems = append(problems, rpc.EnumMismatches[adminpb.AuditOrigin](moddelegation.AuditOrigins())...)
	problems = append(problems, rpc.EnumMismatches[adminpb.AuthorizationSource](moddelegation.AuthorizationSources())...)
	problems = append(problems, rpc.EnumMismatches[adminpb.AuthorizationAction](moddelegation.AuthorizationActions())...)
	problems = append(problems, rpc.EnumMismatches[adminpb.PreflightDenial](preflightDenialCodes())...)
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return fmt.Errorf("httpapi/delegation: enum declarations disagree: %s", strings.Join(problems, "; "))
}

func declarationProblems(enum string, d protoreflect.EnumDescriptor, tableSize int, lookup func(int32) (string, bool), storedName func(string) string, registry []string) []string {
	var problems []string
	declared := make([]string, 0, tableSize)
	values := d.Values()
	prefix := strings.TrimSuffix(string(values.ByNumber(0).Name()), "UNSPECIFIED")
	protoValues := 0
	for i := range values.Len() {
		v := values.Get(i)
		if v.Number() == 0 {
			continue
		}
		protoValues++
		stored, ok := lookup(int32(v.Number()))
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s.%s has no declaration", enum, v.Name()))
		case stored != storedName(strings.TrimPrefix(string(v.Name()), prefix)):
			problems = append(problems, fmt.Sprintf("%s.%s is declared as %q, not %q", enum, v.Name(), stored, storedName(strings.TrimPrefix(string(v.Name()), prefix))))
		default:
			declared = append(declared, stored)
		}
	}
	if tableSize != protoValues {
		problems = append(problems, fmt.Sprintf("%s declaration table has %d entries, the proto enum has %d values", enum, tableSize, protoValues))
	}
	slices.Sort(declared)
	for _, r := range registry {
		if !slices.Contains(declared, r) {
			problems = append(problems, fmt.Sprintf("%s: module value %q is not declared", enum, r))
		}
	}
	for _, s := range declared {
		if !slices.Contains(registry, s) {
			problems = append(problems, fmt.Sprintf("%s: declared value %q is not a module value", enum, s))
		}
	}
	return problems
}

func CheckStoredCodes(ctx context.Context, src ConstraintSource) error {
	if err := CheckEnums(); err != nil {
		return err
	}
	names := StoredConstraints()
	got, err := src.ConstraintValues(ctx, names...)
	if err != nil {
		return fmt.Errorf("httpapi/delegation: read stored codes: %w", err)
	}
	var problems []string
	for _, c := range storedChecks {
		want := c.stored()
		have := got[c.constraint]
		for _, w := range want {
			if !slices.Contains(have, w) {
				problems = append(problems, fmt.Sprintf("%s (%s): declared value %q is not allowed by the CHECK", c.constraint, c.enum, w))
			}
		}
		for _, h := range have {
			if !slices.Contains(want, h) {
				problems = append(problems, fmt.Sprintf("%s (%s): the CHECK allows %q, which is not declared", c.constraint, c.enum, h))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return fmt.Errorf("httpapi/delegation: stored codes disagree with the declarations: %s", strings.Join(problems, "; "))
}
