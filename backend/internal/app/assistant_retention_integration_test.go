//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestAccountDeletionRacingANewAssistantChatAddsNoSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	m := assembleQuoteModules(t, ctx, d)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	chat := assistant.New(assistant.Deps{
		DB: d, LLM: llm.New(llm.Assistant, llm.Config{}, logger), Orders: &ordering.Module{}, Sellers: &seller.Module{}, Buyers: m.buyers, Now: time.Now,
	})
	t.Cleanup(func() { _ = chat.Shutdown(context.Background()) })
	profile, err := m.buyers.Profile(ctx, lifecycleAccount(t, ctx, m.accounts, "chat-buyer"))
	if err != nil {
		t.Fatal(err)
	}
	count := func(sql string) int {
		t.Helper()
		var n int
		if err := d.Pool().QueryRow(ctx, "SELECT count(*) FROM "+sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	send := func() error {
		_, err := chat.SubmitTurn(ctx, assistant.SubmitTurnInput{BuyerID: profile.BuyerID, Topic: assistant.TopicChat, Message: "嗨", RequestID: uuid.NewV7().String()})
		return err
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}

	closed, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	deleted, sent := make(chan error, 1), make(chan error, 1)
	go func() {
		deleted <- d.InTx(ctx, func(ctx context.Context) error {
			if err := m.buyers.CloseForDeletion(ctx, profile.BuyerID); err != nil {
				return err
			}
			once.Do(func() { close(closed) })
			<-release
			return nil
		})
	}()
	select {
	case <-closed:
	case err := <-deleted:
		t.Fatalf("刪除帳號沒有走到提交前：%v", err)
	}
	go func() { sent <- send() }()
	var sendErr error
	returned := false
	for !returned && count("pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") == 0 {
		select {
		case sendErr = <-sent:
			returned = true
		case <-ctx.Done():
			close(release)
			t.Fatal("逾時：新對話既沒有結束也沒有等鎖")
		case <-time.After(5 * time.Millisecond):
		}
	}
	close(release)
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if !returned {
		sendErr = <-sent
	}
	if n := count("assistant.sessions"); n != 1 || sendErr == nil {
		t.Fatalf("刪除帳號後有 %d 段對話（要只剩刪除前那一段），送出 err = %v", n, sendErr)
	}
}
