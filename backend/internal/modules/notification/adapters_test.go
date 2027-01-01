package notification

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

func TestPushImageURLAppendsTheKeyToThePrefix(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, PushImagePrefix: "https://media.example/i/card/"})
	if got, want := p.ImageURL("public/a.jpg"), "https://media.example/i/card/public/a.jpg"; got != want {
		t.Fatalf("ImageURL = %q，預期 %q", got, want)
	}
}

func TestAssembledFakeSendersAreWired(t *testing.T) {
	t.Parallel()
	push, mail := fcm.NewFake(nil), resend.NewFake(nil)
	p := portsOf(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Push: fcm.NewFakeSender(push), Mail: resend.NewFakeSender(mail)})
	if _, err := p.Push.Send(context.Background(), []string{"t"}, fcm.Message{}); err != nil {
		t.Fatal(err)
	}
	if err := p.Mail.Send(context.Background(), resend.Email{To: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if len(push.Calls()) != 1 || len(mail.Sent()) != 1 {
		t.Fatalf("push=%d mail=%d，預期各 1", len(push.Calls()), len(mail.Sent()))
	}
}
