package registry

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AnnouncementParams struct {
	AnnouncementID ids.AnnouncementID `json:"announcement_id"`
}

var (
	exampleAnnouncementID = ids.MustParse[ids.AnnouncementID]("0190a000-0000-7000-8000-0000000000a1")
	announcement          = Define(Definition[AnnouncementParams]{
		Name:         "announcement",
		Audiences:    model.Audiences(),
		Fanout:       true,
		FixedLocale:  uitext.EN,
		Category:     model.CategoryAnnouncement,
		Presentation: model.PresentationSystem,
		Channels:     []model.Channel{model.ChannelInbox, model.ChannelPush},
		Load: func(ctx context.Context, src Sources, ps []AnnouncementParams) ([]Loaded, error) {
			ids := make([]ids.AnnouncementID, len(ps))
			for i, p := range ps {
				ids[i] = p.AnnouncementID
			}
			found, err := src.Announcements(ctx, ids)
			if err != nil {
				return nil, err
			}
			out := make([]Loaded, len(ps))
			for i, id := range ids {
				if a, ok := found[id]; ok {
					out[i] = Loaded{Announcement: &a}
				}
			}
			return out, nil
		},
		TextLoaded: func(_ uitext.Locale, _ AnnouncementParams, ld Loaded) (Content, error) {
			if ld.Announcement == nil {
				return Content{}, fmt.Errorf("公告的文字沒有解析")
			}
			return Content{
				Title: uitext.StoredContent(uitext.EN, ld.Announcement.Title),
				Body:  uitext.StoredContent(uitext.EN, ld.Announcement.Body),
			}, nil
		},
		Example:       AnnouncementParams{AnnouncementID: exampleAnnouncementID},
		ExampleLoaded: Loaded{Announcement: &AnnouncementText{Title: "Scheduled maintenance", Body: "The service will be unavailable on Sunday from 02:00 to 03:00."}},
	})
)
var announcementTypes = []Entry{announcement}
