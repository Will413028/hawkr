package charge

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
)

func checkValues(t *testing.T, constraint string) []string {
	t.Helper()
	return checkColumnValues(t, constraint, "status")
}

func checkColumnValues(t *testing.T, constraint, column string) []string {
	t.Helper()
	raw, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`CONSTRAINT ` + constraint + ` CHECK \(` + column + ` IN \(([^)]*)\)\)`).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("schema.sql 沒有 %s", constraint)
	}
	var out []string
	for _, v := range regexp.MustCompile(`'([A-Z_]+)'`).FindAllSubmatch(m[1], -1) {
		out = append(out, string(v[1]))
	}
	return out
}

func names[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

func TestStatusTypesMatchTheSchemaChecks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		constraint string
		values     []string
	}{
		{"payments_status_check", names(model.PaymentStatusValues())},
		{"movements_status_check", names(model.MovementStatusValues())},
		{"refunds_status_check", names(model.RefundStatusValues())},
	} {
		if got := checkValues(t, c.constraint); !slices.Equal(got, c.values) {
			t.Errorf("%s：schema=%v，Go 型別=%v", c.constraint, got, c.values)
		}
	}
	if got, want := checkColumnValues(t, "movements_kind_check", "kind"), names(model.MovementKindValues()); !slices.Equal(got, want) {
		t.Errorf("movements_kind_check：schema=%v，Go 型別=%v", got, want)
	}
	var got []string
	for _, v := range regexp.MustCompile(`'([A-Z_]+)'`).FindAllStringSubmatch(constraintBody(t, "payment_orders_blocked_reason_check"), -1) {
		got = append(got, v[1])
	}
	if want := settleReasonNames(); !slices.Equal(got, want) {
		t.Errorf("payment_orders_blocked_reason_check：schema=%v，Go 型別=%v", got, want)
	}
}

func settleReasonNames() []string {
	vs := model.SettleBlockedReasonValues()
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

func TestTheFakeProviderNameMatchesTheProviderColumnFormat(t *testing.T) {
	t.Parallel()
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`).MatchString(NewFake().Name()) {
		t.Fatalf("provider 名稱 %q 不符合格式", NewFake().Name())
	}
}

func constraintBody(t *testing.T, constraint string) string {
	t.Helper()
	raw, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`CONSTRAINT ` + constraint + ` CHECK (.*)`).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("schema.sql 沒有 %s", constraint)
	}
	return string(m[1])
}

func TestAMovementHasAnExternalIDExactlyWhenItSucceeded(t *testing.T) {
	t.Parallel()
	if body := constraintBody(t, "movements_external_check"); !regexp.MustCompile(`\(status = 'SUCCEEDED'\) = \(external_id IS NOT NULL\)`).MatchString(body) {
		t.Errorf("movements_external_check：%s", body)
	}
	if body := constraintBody(t, "refunds_external_state_check"); !regexp.MustCompile(`'REFUNDING', 'SUCCEEDED', 'FAILED', 'ANOMALY'`).MatchString(body) {
		t.Errorf("refunds_external_state_check：%s", body)
	}
}

func TestOnlyARefusedMovementCanBeRetriedWithAnApproval(t *testing.T) {
	t.Parallel()
	if body := constraintBody(t, "movements_retry_approved_check"); !regexp.MustCompile(`status = 'FAILED'.*failure_reason IN \('PROVIDER_REFUSED', 'THROTTLED', 'PLATFORM_BALANCE'\)`).MatchString(body) {
		t.Errorf("movements_retry_approved_check：%s", body)
	}
}
