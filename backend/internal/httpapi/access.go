package httpapi

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	httpchat "github.com/Will413028/hawkr/backend/internal/httpapi/chat"
	httpcoupon "github.com/Will413028/hawkr/backend/internal/httpapi/coupon"
	httpcrm "github.com/Will413028/hawkr/backend/internal/httpapi/crm"
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	commonv1alpha1 "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	httpimageai "github.com/Will413028/hawkr/backend/internal/httpapi/imageai"
	httpmoderation "github.com/Will413028/hawkr/backend/internal/httpapi/moderation"
	httpnotification "github.com/Will413028/hawkr/backend/internal/httpapi/notification"
	httpordering "github.com/Will413028/hawkr/backend/internal/httpapi/ordering"
	httpreview "github.com/Will413028/hawkr/backend/internal/httpapi/review"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	httpsellerprocurement "github.com/Will413028/hawkr/backend/internal/httpapi/sellerprocurement"
	httpsocial "github.com/Will413028/hawkr/backend/internal/httpapi/social"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type relation int

const (
	relationOwned relation = iota + 1
	relationParticipant
	relationCounterparty
	relationPublic
	relationOwnershipTransfer
	relationCredential
	relationExternal
	relationServerIgnored
	relationPosition
	relationNeverAccepted
)

type refusal int

const (
	refusalNotFound refusal = iota + 1
	refusalPermissionDenied
	refusalByState
	refusalInvalidCredential
	refusalSilentlyIgnored
	refusalInvalidReference
	refusalUnavailable
	refusalNone
)

func (r relation) neverRefused() bool {
	return r == relationOwnershipTransfer || r == relationExternal || r == relationServerIgnored || r == relationPosition
}

type field struct {
	resource resource
	relation relation
	refusal  refusal
}

func (f field) invalid() string {
	switch {
	case !slices.Contains(resources, f.resource):
		return fmt.Sprintf("的資源種類 %q 不在清單", f.resource)
	case f.relation < relationOwned || f.relation > relationNeverAccepted:
		return fmt.Sprintf("的關係 %d 不合法", int(f.relation))
	case f.refusal < refusalNotFound || f.refusal > refusalNone:
		return fmt.Sprintf("的拒絕樣子 %d 不合法", int(f.refusal))
	case f.relation.neverRefused() != (f.refusal == refusalNone):
		return "的關係和拒絕樣子矛盾"
	}
	return ""
}

type fields = map[string]field

type subjects = map[commonv1alpha1.SubjectKind]field

type procedure struct {
	effect          Effect
	restriction     buyerRestrictionRule
	identities      rpc.CallerIdentity
	viewerReadable  bool
	viewerDependent bool
	delegatedOnly   bool
	fields          fields
	subjects        map[string]subjects
}

const storeIdentities = rpc.CallerStore | rpc.CallerStoreOptional

func (p procedure) invalidIdentities() string {
	switch {
	case p.identities&^rpc.AllCallerIdentities != 0:
		return "的可用身分不合法"
	case p.identities&storeIdentities == storeIdentities:
		return "的店家不能同時是必須有與可以沒有"
	}
	return ""
}

func (p procedure) invalid(audience rpc.Audience) string {
	if why := p.invalidIdentities(); why != "" {
		return why
	}
	needsRestriction := audience == rpc.AudienceApp && p.effect == EffectWrite
	switch {
	case !p.effect.valid():
		return fmt.Sprintf("的動作性質 %d 不合法", int(p.effect))
	case needsRestriction && p.restriction == 0:
		return "沒有買家限制宣告"
	case !needsRestriction && p.restriction != 0:
		return "不是 App 的寫入，不該有買家限制宣告"
	case needsRestriction && !p.restriction.valid():
		return fmt.Sprintf("的買家限制宣告 %d 不合法", int(p.restriction))
	case audience != rpc.AudiencePublic && (p.viewerReadable || p.viewerDependent):
		return "不是公開的方法，不該宣告可讀登入者或回應因人而異"
	case p.viewerDependent && !p.viewerReadable:
		return "回應因人而異卻沒有宣告可讀登入者"
	case audience == rpc.AudiencePublic && p.viewerReadable != (p.identities != 0):
		return "的可讀登入者和可用身分矛盾"
	case audience != rpc.AudienceApp && p.delegatedOnly:
		return "不是 App 的方法，不能是代行專用"
	}
	return ""
}

func (p procedure) subjectProblems(name string) []string {
	var problems []string
	for path, bySubject := range p.subjects {
		if _, ok := p.fields[path]; ok {
			problems = append(problems, name+" 的欄位 "+path+" 同時有單一歸類與依種類的歸類")
		}
		for number, label := range commonv1alpha1.SubjectKind_name {
			kind := commonv1alpha1.SubjectKind(number)
			if kind == commonv1alpha1.SubjectKind_SUBJECT_KIND_UNSPECIFIED {
				continue
			}
			f, ok := bySubject[kind]
			if !ok {
				problems = append(problems, name+" 的欄位 "+path+" 沒有歸類 "+label)
			} else if why := f.invalid(); why != "" {
				problems = append(problems, name+" 的欄位 "+path+"（"+label+"）"+why)
			}
		}
	}
	return problems
}

func (p procedure) pathsWithoutSubjects(paths []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { _, ok := p.subjects[path]; return ok })
}

func fieldProblems(subject string, declared fields, paths []string) []string {
	var problems []string
	for _, path := range paths {
		if _, ok := declared[path]; !ok {
			problems = append(problems, subject+" 的識別欄位 "+path+" 沒有歸類")
		}
	}
	for path, f := range declared {
		if !slices.Contains(paths, path) {
			problems = append(problems, subject+" 歸類了 "+path+"，但它不是請求的識別欄位")
		} else if why := f.invalid(); why != "" {
			problems = append(problems, subject+" 的欄位 "+path+" "+why)
		}
	}
	return problems
}

func checkProcedureTable(scope string, table map[string]procedure, capabilities map[string]seller.Capability, descriptors []protoreflect.ServiceDescriptor) error {
	var problems []string
	declared := map[string]bool{}
	for _, svc := range descriptors {
		methods := svc.Methods()
		for i := range methods.Len() {
			method := methods.Get(i)
			name := "/" + string(svc.FullName()) + "/" + string(method.Name())
			declared[name] = true
			p, ok := table[name]
			if !ok {
				problems = append(problems, name+" 沒有授權宣告")
				continue
			}
			audience, _ := rpc.AudienceOf(name)
			if why := p.invalid(audience); why != "" {
				problems = append(problems, name+" "+why)
			}
			options, _ := method.Options().(*descriptorpb.MethodOptions)
			if options.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS && p.effect != EffectRead {
				problems = append(problems, name+" 的 proto 標了 NO_SIDE_EFFECTS，必須宣告成讀取")
			}
			paths := identifierPaths(method.Input())
			for path := range p.subjects {
				if !slices.Contains(paths, path) {
					problems = append(problems, name+" 歸類了 "+path+"，但它不是請求的識別欄位")
				}
			}
			problems = append(problems, p.subjectProblems(name)...)
			problems = append(problems, fieldProblems(name, p.fields, p.pathsWithoutSubjects(paths))...)
		}
	}
	for name := range table {
		if !declared[name] {
			problems = append(problems, name+" 有宣告，但 service 沒有這個方法")
		}
	}
	for name := range capabilities {
		if table[name].identities&storeIdentities == 0 {
			problems = append(problems, name+" 宣告了賣家能力，可用身分卻沒有店家")
		}
	}
	return declarationError(scope, problems)
}

func declarationError(scope string, problems []string) error {
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return fmt.Errorf("%s：%s", scope, strings.Join(problems, "；"))
}

func entryCapabilities() map[string]seller.Capability {
	return mergeCapabilities(httpcatalog.Capabilities(), httpcoupon.Capabilities(), httpdelegation.Capabilities(),
		httpnotification.Capabilities(), httpordering.Capabilities())
}

func allCapabilities() map[string]seller.Capability {
	return mergeCapabilities(entryCapabilities(), httpchat.Capabilities(), httpcrm.Capabilities(), httpimageai.Capabilities(),
		httpmoderation.Capabilities(), httpreview.Capabilities(), httpseller.Capabilities(), httpsellerprocurement.Capabilities(),
		httpsocial.Capabilities())
}

func mergeCapabilities(sets ...map[string]seller.Capability) map[string]seller.Capability {
	out := map[string]seller.Capability{}
	for _, set := range sets {
		maps.Copy(out, set)
	}
	return out
}

func accessOf(p procedure, capability seller.Capability) rpc.Access {
	return rpc.Access{Identities: p.identities, ViewerReadable: p.viewerReadable, EntryCapability: capability}
}

func accessTable(table map[string]procedure, entry map[string]seller.Capability) map[string]rpc.Access {
	out := make(map[string]rpc.Access, len(table))
	for name, p := range table {
		out[name] = accessOf(p, entry[name])
	}
	return out
}

func checkCustomerProcedures(services []service) error {
	descriptors, err := customerServiceDescriptors(services)
	if err != nil {
		return err
	}
	if err := httpdelegation.CheckDeclarations(); err != nil {
		return err
	}
	if err := httpimageai.CheckDeclarations(); err != nil {
		return err
	}
	return checkProcedureTable("httpapi/procedures", customerProcedures, allCapabilities(), descriptors)
}

func checkFileRoute(pattern string, p *procedure, capability seller.Capability) error {
	admin := adminauth.IsAdminFileRoute(pattern)
	switch {
	case admin && capability != "":
		return fmt.Errorf("httpapi：%s 是後台的檔案路由，不能有賣家能力", pattern)
	case admin && p != nil:
		return fmt.Errorf("httpapi：%s 是後台的檔案路由，不能有顧客宣告", pattern)
	case admin:
		return nil
	case p == nil:
		return fmt.Errorf("httpapi：%s 沒有授權宣告", pattern)
	}
	var problems []string
	method, _, _ := strings.Cut(pattern, " ")
	if method != http.MethodGet && method != http.MethodPut {
		problems = append(problems, pattern+" 的 HTTP 方法不在檔案路由的範圍")
	}
	if why := p.invalidIdentities(); why != "" {
		problems = append(problems, pattern+" "+why)
	}
	if capability != "" && p.identities&storeIdentities == 0 {
		problems = append(problems, pattern+" 宣告了賣家能力，但可用身分沒有店家")
	}
	if p.identities == 0 {
		problems = append(problems, pattern+" 沒有可用身分")
	}
	if p.effect != 0 || p.restriction != 0 || p.viewerReadable || p.viewerDependent || p.delegatedOnly || p.subjects != nil {
		problems = append(problems, pattern+" 只能宣告可用身分與路徑欄位")
	}
	problems = append(problems, fieldProblems(pattern, p.fields, pathWildcards(pattern))...)
	return declarationError("httpapi/files", problems)
}

func pathWildcards(pattern string) []string {
	var out []string
	for _, segment := range strings.Split(pattern, "/") {
		name, ok := strings.CutPrefix(segment, "{")
		if !ok {
			continue
		}
		if name = strings.TrimSuffix(strings.TrimSuffix(name, "}"), "..."); name != "$" {
			out = append(out, name)
		}
	}
	return out
}
