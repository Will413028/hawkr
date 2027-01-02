//go:build integration

package delegation

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) lastActive(t *testing.T, id ids.DelegationSessionID) time.Time {
	t.Helper()
	var at time.Time
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT last_active_at FROM delegation.delegated_operation_sessions WHERE id = $1`, id).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestAnotherAdminsSessionIsIndistinguishableFromAMissingOne(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	owner := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	f.grant(t, owner, testStore)
	s := f.start(t, startInput(owner, testStore, "ik-own"))
	ended := f.collectEnded()
	var logs bytes.Buffer
	deps := f.deps()
	deps.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	m := newModule(deps)
	missing := ids.New[ids.DelegationSessionID](uuid.NewV7)

	_, otherRead := m.OwnDelegationSession(ctx, s.Session.ID, other)
	_, missingRead := m.OwnDelegationSession(ctx, missing, other)
	_, otherEnd := m.EndOwnDelegationSession(ctx, s.Session.ID, other)
	_, missingEnd := m.EndOwnDelegationSession(ctx, missing, other)
	for _, c := range []struct {
		name string
		err  error
	}{{"read other", otherRead}, {"read missing", missingRead}, {"end other", otherEnd}, {"end missing", missingEnd}} {
		name, err := c.name, c.err
		if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialSessionNotFound {
			t.Fatalf("%s = %v，預期找不到", name, err)
		}
		if err.Error() != missingRead.Error() || errsentence.Of(err) != errsentence.Of(missingRead) {
			t.Errorf("%s 的錯誤 %q 與不存在的 %q 不同", name, err, missingRead)
		}
	}
	if len(*ended) != 0 || f.storedEndReason(t, s.Session.ID) != "" {
		t.Fatalf("別人的結束請求改到了工作階段：%+v", *ended)
	}

	var lines []string
	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.Contains(line, "security_event=delegation_session_not_owned") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 4 {
		t.Fatalf("安全 log = %d 筆：%s", len(lines), logs.String())
	}
	ownID, adminID := "session_id="+s.Session.ID.String()+" ", "admin_id="+other.String()+" "
	belongs := 0
	for _, line := range lines {
		if !strings.Contains(line, adminID) || strings.Contains(line, "@") {
			t.Errorf("安全 log 要記登入者且不記個資：%s", line)
		}
		if strings.Contains(line, "owned_by_another=true") {
			belongs++
			if !strings.Contains(line, ownID) {
				t.Errorf("屬於他人的紀錄要帶 session ID：%s", line)
			}
		}
	}
	if belongs != 2 {
		t.Fatalf("屬於他人的紀錄 = %d：%s", belongs, logs.String())
	}
}

func TestOwnSessionShowsTheCurrentCapabilitiesWithoutExtendingIdleness(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore, model.CapabilityProductsRead, CapabilityProductsWrite)
	s := f.start(t, startInput(admin, testStore, "ik-own"))
	read := func() DelegationSession {
		t.Helper()
		got, err := f.m.OwnDelegationSession(ctx, s.Session.ID, admin)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if got := read(); got.Status != DelegationActive || !sameCapabilitySet(got.Capabilities, []Capability{model.CapabilityProductsRead, CapabilityProductsWrite}) {
		t.Fatalf("授權調整前 = %s %v", got.Status, got.Capabilities)
	}
	if _, err := f.m.UpdateDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityProductsRead)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Status != DelegationActive || !sameCapabilitySet(got.Capabilities, []Capability{model.CapabilityProductsRead}) {
		t.Fatalf("店家收回授權後 = %s %v", got.Status, got.Capabilities)
	}

	before := f.lastActive(t, s.Session.ID)
	f.now = f.now.Add(model.DelegationIdleTimeout - time.Minute)
	if got := read(); got.Status != DelegationActive {
		t.Fatalf("閒置期限前 = %s", got.Status)
	}
	if after := f.lastActive(t, s.Session.ID); !after.Equal(before) {
		t.Fatalf("GetSession 順延了閒置期限：%s -> %s", before, after)
	}
	f.now = f.now.Add(2 * time.Minute)
	if got := read(); got.Status != model.DelegationExpired || len(got.Capabilities) != 0 {
		t.Fatalf("閒置逾時後 = %s %v", got.Status, got.Capabilities)
	}
}

func TestEndingTheOwnSessionEndsItOnce(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	governor := f.delegationAdmin(t, "governor@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-own"))
	ended := f.collectEnded()

	first, err := f.m.EndOwnDelegationSession(ctx, s.Session.ID, admin)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status == DelegationActive || first.EndedAt == nil || first.EndReason != EndedByOperator || len(first.Capabilities) != 0 {
		t.Fatalf("結束後 = %+v", first)
	}
	f.now = f.now.Add(time.Minute)
	again, err := f.m.EndOwnDelegationSession(ctx, s.Session.ID, admin)
	if err != nil {
		t.Fatal(err)
	}
	if again.EndedAt == nil || !again.EndedAt.Equal(*first.EndedAt) || again.Revision != first.Revision || again.EndReason != EndedByOperator {
		t.Fatalf("重複結束改了狀態：%+v -> %+v", first, again)
	}
	if len(*ended) != 1 {
		t.Fatalf("結束事件 = %+v", *ended)
	}

	next := f.start(t, startInput(admin, testStore, "ik-own-2"))
	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: next.Session.ID, AdminID: governor, Reason: "治理撤銷"}); err != nil {
		t.Fatal(err)
	}
	revoked, err := f.m.EndOwnDelegationSession(ctx, next.Session.ID, admin)
	if err != nil || revoked.Status != model.DelegationRevoked || revoked.EndReason != EndRevoked || revoked.RevokedByDisplayName == nil {
		t.Fatalf("結束已撤銷的工作階段 = %+v, %v", revoked, err)
	}
}

func TestEndingAnExpiredOwnSessionKeepsTheExpiryReason(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-own"))
	ended := f.collectEnded()
	f.now = f.now.Add(model.DelegationIdleTimeout + time.Minute)

	got, err := f.m.EndOwnDelegationSession(ctx, s.Session.ID, admin)
	if err != nil {
		t.Fatal(err)
	}
	if got.EndReason != EndIdleExpired || got.EndedAt == nil {
		t.Fatalf("結束已閒置到期的工作階段 = %+v", got)
	}
	if len(*ended) != 1 || (*ended)[0].EndReason != EndIdleExpired {
		t.Fatalf("結束事件 = %+v", *ended)
	}
}
