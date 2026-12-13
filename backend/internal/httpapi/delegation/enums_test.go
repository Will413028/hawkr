package delegation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func TestEnumDeclarationsAgreeWithTheProtoAndTheModule(t *testing.T) {
	if err := CheckEnums(); err != nil {
		t.Fatal(err)
	}
}

func TestEveryProtoAuditActionIsDeclared(t *testing.T) {
	values := dpb.AuditAction(0).Descriptor().Values()
	for i := range values.Len() {
		n := dpb.AuditAction(values.Get(i).Number())
		if n == dpb.AuditAction_AUDIT_ACTION_UNSPECIFIED {
			continue
		}
		if _, ok := AuditActionDeclarations[n]; !ok {
			t.Errorf("%s has no declaration", n)
		}
	}
	if len(AuditActionDeclarations) != len(moddelegation.AuditActions()) {
		t.Errorf("declarations = %d, module actions = %d", len(AuditActionDeclarations), len(moddelegation.AuditActions()))
	}
}

func TestDeclarationProblemsNamesAMissingAction(t *testing.T) {
	without := dpb.AuditAction_AUDIT_ACTION_PRODUCT_DELETE
	problems := declarationProblems("AuditAction", dpb.AuditAction(0).Descriptor(), len(AuditActionDeclarations)-1, func(n int32) (string, bool) {
		if dpb.AuditAction(n) == without {
			return "", false
		}
		s, ok := AuditActionDeclarations[dpb.AuditAction(n)]
		return string(s), ok
	}, func(name string) string { return name }, strsOf(moddelegation.AuditActions()))
	joined := strings.Join(problems, ";")
	if !strings.Contains(joined, "AUDIT_ACTION_PRODUCT_DELETE has no declaration") || !strings.Contains(joined, `module value "PRODUCT_DELETE" is not declared`) {
		t.Fatalf("problems = %v", problems)
	}
}

func strsOf(in []moddelegation.AuditAction) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

type fakeConstraints map[string][]string

func (f fakeConstraints) ConstraintValues(_ context.Context, names ...string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, n := range names {
		if v, ok := f[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

func exactConstraints() fakeConstraints {
	out := fakeConstraints{}
	for _, c := range storedChecks {
		out[c.constraint] = c.stored()
	}
	return out
}

func TestCheckStoredCodesAcceptsMatchingConstraints(t *testing.T) {
	if err := CheckStoredCodes(context.Background(), exactConstraints()); err != nil {
		t.Fatal(err)
	}
}

func TestCheckStoredCodesRejectsADisagreeingConstraint(t *testing.T) {
	c := exactConstraints()
	const name = "admin_operation_audit_logs_action_check"
	c[name] = slices.DeleteFunc(slices.Clone(c[name]), func(s string) bool { return s == "PRODUCT_DELETE" })
	err := CheckStoredCodes(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "PRODUCT_DELETE") {
		t.Fatalf("err = %v", err)
	}
	c = exactConstraints()
	c["delegated_operation_sessions_capabilities_check"] = append(c["delegated_operation_sessions_capabilities_check"], "orders.write")
	if err := CheckStoredCodes(context.Background(), c); err == nil || !strings.Contains(err.Error(), "orders.write") {
		t.Fatalf("err = %v", err)
	}
}

type failingConstraints struct{}

func (failingConstraints) ConstraintValues(context.Context, ...string) (map[string][]string, error) {
	return nil, errors.New("down")
}

func TestCheckStoredCodesFailsWhenTheConstraintsCannotBeRead(t *testing.T) {
	if err := CheckStoredCodes(context.Background(), failingConstraints{}); err == nil {
		t.Fatal("want an error")
	}
}
