package account

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"slices"
	"testing"
	"time"
)

func deadlineCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func TestFakeAcquireWithTheSameKeyReturnsTheSameAccountAndConfigureIsRepeatable(t *testing.T) {
	f := NewFake()
	ctx := deadlineCtx(t)
	a, err := f.AcquireAccount(ctx, AcquireInput{StoreID: idfixture.Store(1), IdempotencyKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.AcquireAccount(ctx, AcquireInput{StoreID: idfixture.Store(1), IdempotencyKey: "k"})
	if err != nil || a != b || f.Accounts() != 1 {
		t.Fatalf("a=%q b=%q err=%v 帳戶數=%d", a, b, err, f.Accounts())
	}
	for _, email := range []string{"old@example.com", "new@example.com"} {
		if err := f.ConfigureAccount(ctx, ConfigureInput{ExternalID: a, ContactEmail: email}); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.ConfigureEmails(); !slices.Equal(got, []string{"old@example.com", "new@example.com"}) {
		t.Fatalf("信箱 %v", got)
	}
	if err := f.ConfigureAccount(ctx, ConfigureInput{ExternalID: "nope", ContactEmail: "x@example.com"}); !errors.Is(err, ErrPermanent) {
		t.Fatalf("不存在的帳戶應是永久失敗：%v", err)
	}
}

func TestFakeAcquireThatLosesItsResponseStillCreatesTheAccountForTheKey(t *testing.T) {
	f := NewFake()
	ctx := deadlineCtx(t)
	f.FailAcquireAfterCreate(errors.New("timeout"))
	if _, err := f.AcquireAccount(ctx, AcquireInput{StoreID: idfixture.Store(1), IdempotencyKey: "k"}); err == nil {
		t.Fatal("應回錯誤")
	}
	id, err := f.AcquireAccount(ctx, AcquireInput{StoreID: idfixture.Store(1), IdempotencyKey: "k"})
	if err != nil || id == "" || f.Accounts() != 1 {
		t.Fatalf("id=%q err=%v 帳戶數=%d", id, err, f.Accounts())
	}
}
