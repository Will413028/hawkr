//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestANewAssistantChatAfterAccountDeletionAddsNoSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	m := assembleQuoteModules(t, ctx, d)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	chat := newTestServe(t, m.all, llm.New(llm.Assistant, llm.Config{}, logger)).Assistant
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

	if err := m.buyers.CloseForDeletion(ctx, profile.BuyerID); err != nil {
		t.Fatal(err)
	}
	sendErr := send()
	if n := count("assistant.sessions"); n != 1 || sendErr == nil {
		t.Fatalf("刪除帳號後有 %d 段對話（要只剩刪除前那一段），送出 err = %v", n, sendErr)
	}
}
