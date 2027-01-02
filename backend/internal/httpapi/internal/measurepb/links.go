package measurepb

import (
	"context"
	"errors"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"google.golang.org/protobuf/types/known/timestamppb"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type ContentSource interface {
	AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error)
	MeasureEvidence(ctx context.Context, ms []moderation.Measure, full bool) (map[EvidenceKey]Evidence, error)
	SnapshotEvidence(ctx context.Context, refs []contentkind.EvidenceSnapshotRef) (map[uuid.UUID]Evidence, error)
}

type EvidenceKey struct {
	MeasureID ids.MeasureID
	Kind      contentkind.Kind
	ID        uuid.UUID
}

type EvidenceLink struct {
	PostID   uuid.UUID
	StoreID  ids.StoreID
	ThreadID uuid.UUID
}

type Evidence struct {
	State      moderation.SnapshotState
	Body       string
	AuthoredAt time.Time
	Images     []*modpb.EvidenceImage
	Link       EvidenceLink
}

var errLinksRequired = errors.New("httpapi/measurepb：措施有內容下架對象，但沒有 ContentSource 可讀證據與連結目標")

func hasTakedownContents(ms []moderation.Measure) bool {
	for _, m := range ms {
		if len(m.Contents) > 0 {
			return true
		}
	}
	return false
}

func ApplyEvidence(ctx context.Context, src ContentSource, ms []moderation.Measure, refsOf func(i int) []*modsharedpb.ContentRef, bodies func(i int, key EvidenceKey, e Evidence)) error {
	if !hasTakedownContents(ms) {
		return nil
	}
	if src == nil {
		return errLinksRequired
	}
	evidence, err := src.MeasureEvidence(ctx, ms, bodies != nil)
	if err != nil {
		return err
	}
	var posts []uuid.UUID
	var threads []social.ForumThread
	seenPost, seenThread := map[uuid.UUID]bool{}, map[social.ForumThread]bool{}
	for _, m := range ms {
		for _, c := range m.Contents {
			e := evidence[EvidenceKey{m.ID, c.Kind, c.ID}]
			if e.State != moderation.SnapshotCaptured || e.Link == (EvidenceLink{}) {
				continue
			}
			if e.Link.PostID != uuid.Nil() {
				if !seenPost[e.Link.PostID] {
					seenPost[e.Link.PostID] = true
					posts = append(posts, e.Link.PostID)
				}
			} else if t := (social.ForumThread{StoreID: e.Link.StoreID, ThreadID: e.Link.ThreadID}); !seenThread[t] {
				seenThread[t] = true
				threads = append(threads, t)
			}
		}
	}
	var av social.LinkAvailability
	if len(posts) > 0 || len(threads) > 0 {
		if av, err = src.AvailableLinks(ctx, posts, threads); err != nil {
			return err
		}
	}
	for i, m := range ms {
		refs := refsOf(i)
		for j, c := range m.Contents {
			key := EvidenceKey{m.ID, c.Kind, c.ID}
			e := evidence[key]
			state := e.State
			if state == "" {
				state = moderation.SnapshotCleared
			}
			refs[j].SnapshotState = rpc.EnumToProto[modsharedpb.ContentSnapshotState](state)
			if state != moderation.SnapshotCaptured {
				continue
			}
			refs[j].Excerpt = moderation.Excerpt(e.Body)
			if !e.AuthoredAt.IsZero() {
				refs[j].AuthoredTime = timestamppb.New(e.AuthoredAt)
			}
			switch {
			case e.Link.PostID != uuid.Nil():
				refs[j].Link = &modsharedpb.ContentRef_PostId{PostId: e.Link.PostID.String()}
				refs[j].LinkAvailable = av.Posts[e.Link.PostID]
			case e.Link.ThreadID != uuid.Nil():
				refs[j].Link = &modsharedpb.ContentRef_ForumThread{ForumThread: &modsharedpb.ForumThreadLink{StoreId: e.Link.StoreID.String(), ThreadId: e.Link.ThreadID.String()}}
				refs[j].LinkAvailable = av.Threads[social.ForumThread{StoreID: e.Link.StoreID, ThreadID: e.Link.ThreadID}]
			}
			if bodies != nil {
				bodies(i, key, e)
			}
		}
	}
	return nil
}

func adminMeasuresWith(ctx context.Context, src ContentSource, ms []moderation.Measure, withBodies bool) ([]*modpb.Measure, error) {
	out := toAdminMeasures(ms)
	var bodies func(int, EvidenceKey, Evidence)
	if withBodies {
		bodies = func(i int, key EvidenceKey, e Evidence) {
			out[i].ContentBodies = append(out[i].ContentBodies, &modpb.MeasureContentBody{
				Kind: rpc.EnumToProto[commonpb.SubjectKind](key.Kind), Id: key.ID.String(), Body: e.Body, Images: e.Images,
			})
		}
	}
	if err := ApplyEvidence(ctx, src, ms, func(i int) []*modsharedpb.ContentRef { return out[i].Contents }, bodies); err != nil {
		return nil, err
	}
	return out, nil
}

func AdminMeasures(ctx context.Context, src ContentSource, ms []moderation.Measure) ([]*modpb.Measure, error) {
	return adminMeasuresWith(ctx, src, ms, false)
}

func AdminMeasure(ctx context.Context, src ContentSource, m moderation.Measure) (*modpb.Measure, error) {
	out, err := adminMeasuresWith(ctx, src, []moderation.Measure{m}, true)
	if err != nil {
		return nil, err
	}
	return out[0], nil
}
