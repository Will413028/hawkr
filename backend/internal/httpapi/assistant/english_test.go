package assistant

import (
	"errors"
	"testing"
	"time"
	"unicode"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestSendAssistantMessageRejectsAnEmptyMessageInEnglish(t *testing.T) {
	c, _ := setup(t, &fakeModule{}, time.Second)
	req := asAccount(connect.NewRequest(send(pb.AssistantTopic_ASSISTANT_TOPIC_ORDERS, "")), accountID)
	req.Header().Set("Accept-Language", "en")
	_, err := c.SendAssistantMessage(t.Context(), req)
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
		t.Fatalf("err = %v", err)
	}
	want := text.AssistantMessageRequired(uitext.EN).String()
	var got []string
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.LocalizedMessage:
			got = append(got, m.GetMessage())
		case *errdetails.BadRequest:
			for _, f := range m.GetFieldViolations() {
				got = append(got, f.GetLocalizedMessage().GetMessage())
			}
		}
	}
	if len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("句子 = %q，預期整個錯誤與欄位都是 %q", got, want)
	}
	for _, r := range want {
		if unicode.Is(unicode.Han, r) {
			t.Fatalf("英文句含漢字：%q", want)
		}
	}
}
