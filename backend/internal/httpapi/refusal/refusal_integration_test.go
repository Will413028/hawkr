//go:build integration

package refusal_test

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type probe struct {
	target   string
	absent   string
	as       func(t *testing.T, sent string) (proto.Message, error)
	public   func(t *testing.T) (proto.Message, error)
	owner    func(t *testing.T)
	snapshot func(t *testing.T) string
	secrets  []string
}

type caseSetup func(t *testing.T, w *world) probe

type answer struct {
	err   *connect.Error
	shown string
}

func TestForeignIDsAreRefusedAsDeclared(t *testing.T) {
	cases := map[string]caseSetup{}
	for _, set := range []map[string]caseSetup{identityCases(), buyerCases(), paymentCases(), assistantCases(), procurementCases(),
		catalogCases(), crmCases(), couponCases(), delegationCases(), mediaCases(), sellerProcurementCases(),
		sellerPaymentCases(), sellerShippingCases(), sellerModerationCases(), sellerStoreCases(), sellerKYCCases(), fileCases(),
		orderingCases(), chatCases(), moderationCases(), notificationCases(), reviewCases(), socialCases()} {
		maps.Copy(cases, set)
	}
	if got, want := slices.Sorted(maps.Keys(cases)), slices.Sorted(slices.Values(coveredFields)); !slices.Equal(got, want) {
		t.Fatalf("實作的案例 = %q，名單 = %q", got, want)
	}
	declared := declaredFields()
	w := newWorld(t)
	for _, key := range coveredFields {
		t.Run(strings.ReplaceAll(strings.TrimPrefix(key, "/hawkr."), "/", "."), func(t *testing.T) {
			p := cases[key](t, w)
			check(t, declared[key], p)
		})
	}
}

func check(t *testing.T, refusal string, p probe) {
	t.Helper()
	before := p.snapshot(t)
	if refusal == httpapi.RefusedByState {
		if p.public == nil {
			t.Fatal("拒絕樣子 by_state 的案例要給公開狀態的目標")
		}
		if _, err := p.public(t); err == nil || connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("公開狀態要回 %v，得到 %v", connect.CodePermissionDenied, err)
		}
	}
	target := observe(t, p, p.target)
	absent := observe(t, p, p.absent)
	wantRefusal(t, refusal, target, absent)
	for _, seen := range []answer{target, absent} {
		for _, secret := range p.secrets {
			if secret == "" {
				t.Fatal("secrets 不得有空字串")
			}
			if strings.Contains(seen.shown, secret) {
				t.Errorf("乙的回應含有甲的資料 %q：%s", secret, seen.shown)
			}
		}
	}
	if after := p.snapshot(t); after != before {
		t.Errorf("甲的資料變了\n之前：%s\n之後：%s", before, after)
	}
	p.owner(t)
}

func observe(t *testing.T, p probe, sent string) answer {
	t.Helper()
	msg, err := p.as(t, sent)
	out := answer{}
	var shown string
	if err != nil {
		var ce *connect.Error
		if !errors.As(err, &ce) {
			t.Fatalf("不是 Connect 錯誤：%v", err)
		}
		out.err = ce
		parts := []string{ce.Code().String(), ce.Message()}
		for _, d := range ce.Details() {
			value, verr := d.Value()
			if verr != nil {
				t.Fatal(verr)
			}
			parts = append(parts, d.Type()+" "+render(t, value))
		}
		shown = strings.Join(parts, " | ")
	} else {
		shown = render(t, msg)
	}
	out.shown = redact(shown, sent)
	return out
}

func render(t *testing.T, msg proto.Message) string {
	t.Helper()
	if msg == nil {
		return ""
	}
	b, err := protojson.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantRefusal(t *testing.T, refusal string, target, absent answer) {
	t.Helper()
	wantCode := func(codes ...connect.Code) {
		t.Helper()
		if target.err == nil || !slices.Contains(codes, target.err.Code()) {
			t.Errorf("甲的 ID 得到 %s，要 %v", target.shown, codes)
		}
	}
	switch refusal {
	case httpapi.RefusedNotFound:
		wantCode(connect.CodeNotFound)
	case httpapi.RefusedPermissionDenied:
		wantCode(connect.CodePermissionDenied)
		return
	case httpapi.RefusedInvalidReference:
		wantCode(connect.CodeInvalidArgument)
	case httpapi.RefusedInvalidProof:
		wantCode(connect.CodeInvalidArgument, connect.CodeUnauthenticated)
	case httpapi.RefusedUnavailable:
		wantCode(connect.CodeFailedPrecondition)
	case httpapi.RefusedSilentlyIgnored:
		if target.err != nil || absent.err != nil {
			t.Errorf("靜默略過不該回錯誤：甲的 ID %s；不存在的 ID %s", target.shown, absent.shown)
		}
	case httpapi.RefusedByState:
		wantCode(connect.CodeNotFound)
	case httpapi.RefusedStaleRevision:
		wantCode(connect.CodeAborted)
	default:
		t.Fatalf("沒有處理拒絕樣子 %q", refusal)
	}
	if target.shown != absent.shown {
		t.Errorf("甲的 ID 和不存在的 ID 回應不同\n甲的：%s\n不存在：%s", target.shown, absent.shown)
	}
}

func as[T any](a actor, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if a.token != "" {
		req.Header().Set("Authorization", "Bearer "+a.token)
	}
	return req
}

func reply[T any, P interface {
	*T
	proto.Message
}](res *connect.Response[T], err error) (proto.Message, error) {
	if err != nil {
		return nil, err
	}
	return P(res.Msg), nil
}

func ok[T any](t *testing.T, res *connect.Response[T], err error) *T {
	t.Helper()
	if err != nil {
		t.Fatalf("甲自己的呼叫要成功：%v", err)
	}
	return res.Msg
}

func newUUID() string { return uuid.NewV4().String() }

func key(service, method, field string) string {
	return "/hawkr." + service + "/" + method + " " + field
}

func nonce() string { return strings.ReplaceAll(uuid.NewV4().String(), "-", "")[:12] }

const missingNumber = "900000000000017"

func missingOrderNo() string { return fmt.Sprintf("T%s", nonce()) }

func unknownToken(like string) string {
	out := ""
	for len(out) < len(like) {
		out += strings.ReplaceAll(uuid.NewV4().String(), "-", "")
	}
	return out[:len(like)]
}

func redact(shown, sent string) string {
	if _, err := strconv.ParseUint(sent, 10, 64); err == nil {
		return regexp.MustCompile(`\b`+sent+`\b`).ReplaceAllString(shown, "<sent>")
	}
	return strings.ReplaceAll(shown, sent, "<sent>")
}
