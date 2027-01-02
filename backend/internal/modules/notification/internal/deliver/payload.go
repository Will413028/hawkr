package deliver

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
)

const (
	DataDeepLink          = "deep_link"
	DataStateRefreshHints = "state_refresh_hints"
	DataInboxItemID       = "inbox_item_id"

	StateRefreshHintPrefix = "STATE_REFRESH_HINT_"
)

func pushMessage(p plan, inboxItemID *ids.InboxItemID, imageURL string) fcm.Message {
	data := map[string]string{}
	if p.rendered.DeepLink != "" {
		data[DataDeepLink] = p.rendered.DeepLink
	}
	if h := hints(p.rendered.StateHint); h != "" {
		data[DataStateRefreshHints] = h
	}
	if inboxItemID != nil {
		data[DataInboxItemID] = inboxItemID.String()
	}
	return fcm.Message{Title: p.rendered.Title, Body: p.rendered.Body, ImageURL: imageURL, Data: data}
}

func hints(h model.StateHint) string {
	if h == model.StateHintNone {
		return ""
	}
	return StateRefreshHintPrefix + string(h)
}
