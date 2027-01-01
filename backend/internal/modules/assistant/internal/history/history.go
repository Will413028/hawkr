package history

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const MaxMessages = 100

const eventsPerMessage = 4

func Latest(ctx context.Context, sessions session.Service, buyerID ids.BuyerID) (model.History, error) {
	userID := buyerID.String()
	list, err := sessions.List(ctx, &session.ListRequest{AppName: buyeragent.AppName, UserID: userID})
	if err != nil {
		return model.History{}, fmt.Errorf("assistant：列對話：%w", err)
	}
	if len(list.Sessions) == 0 {
		return model.History{}, nil
	}
	latest := list.Sessions[0]
	for _, s := range list.Sessions[1:] {
		if s.LastUpdateTime().After(latest.LastUpdateTime()) {
			latest = s
		}
	}
	got, err := sessions.Get(ctx, &session.GetRequest{AppName: buyeragent.AppName, UserID: userID, SessionID: latest.ID(), NumRecentEvents: MaxMessages * eventsPerMessage})
	if errors.Is(err, session.ErrNotFound) {
		return model.History{}, nil
	}
	if err != nil {
		return model.History{}, fmt.Errorf("assistant：讀對話：%w", err)
	}
	out := model.History{SessionID: latest.ID(), Messages: []model.Message{}}
	for ev := range got.Session.Events().All() {
		if ev.Content == nil {
			continue
		}
		var text string
		for _, part := range ev.Content.Parts {
			if part.Thought {
				continue
			}
			text += part.Text
		}
		if text == "" {
			continue
		}
		role := model.RoleAssistant
		if ev.Content.Role == string(genai.RoleUser) {
			role = model.RoleUser
		}
		out.Messages = append(out.Messages, model.Message{Role: role, Text: text, Time: ev.Timestamp})
	}
	if len(out.Messages) > MaxMessages {
		out.Messages = out.Messages[len(out.Messages)-MaxMessages:]
	}
	return out, nil
}
