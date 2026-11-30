package seller

import (
	"context"
	"errors"
	"time"
	"uuid"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ContentSource 把措施的內容對象接到它的證據：連結目標此刻還在不在（social）、擁有內容的模組在措施當下凍結的快照（social、im、review），
// 與 moderation 轉交的案件快照（f2 退場）。seller 模組不讀這些模組，由這一層在讀取措施時把兩邊接起來（A7-D29、D37、D39）。
type ContentSource interface {
	AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error)
	MeasureEvidence(ctx context.Context, ms []model.Measure, full bool) (map[EvidenceKey]Evidence, error)
}

type EvidenceKey struct {
	MeasureID uuid.UUID
	Kind      model.ContentKind
	ID        uuid.UUID
}

type EvidenceLink struct {
	PostID   uuid.UUID
	StoreID  int64
	ThreadID uuid.UUID
}

type Evidence struct {
	State      model.SnapshotState
	Body       string
	AuthoredAt time.Time
	ImageCount int32
	Link       EvidenceLink
}

var errLinksRequired = errors.New("httpapi/seller：措施有內容下架對象，但沒有 ContentSource 可讀證據與連結目標")

func hasTakedownContents(ms []model.Measure) bool {
	for _, m := range ms {
		if len(m.Contents) > 0 {
			return true
		}
	}
	return false
}

func applyEvidence(ctx context.Context, src ContentSource, ms []model.Measure, refsOf func(i int) []*pb.ContentRef, bodies func(i int, key EvidenceKey, e Evidence)) error {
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
			if e.State != model.SnapshotCaptured || e.Link == (EvidenceLink{}) {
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
				state = model.SnapshotCleared
			}
			refs[j].SnapshotState = rpc.EnumToProto[pb.ContentSnapshotState](state)
			if state != model.SnapshotCaptured {
				continue
			}
			refs[j].Excerpt, refs[j].AuthoredTime = model.Excerpt(e.Body), timestamppb.New(e.AuthoredAt)
			switch {
			case e.Link.PostID != uuid.Nil():
				refs[j].Link = &pb.ContentRef_PostId{PostId: e.Link.PostID.String()}
				refs[j].LinkAvailable = av.Posts[e.Link.PostID]
			case e.Link.ThreadID != uuid.Nil():
				refs[j].Link = &pb.ContentRef_ForumThread{ForumThread: &pb.ForumThreadLink{StoreId: rpc.FormatID(e.Link.StoreID), ThreadId: e.Link.ThreadID.String()}}
				refs[j].LinkAvailable = av.Threads[social.ForumThread{StoreID: e.Link.StoreID, ThreadID: e.Link.ThreadID}]
			}
			if bodies != nil {
				bodies(i, key, e)
			}
		}
	}
	return nil
}

func sellerMeasures(ctx context.Context, src ContentSource, ms []model.Measure) ([]*pb.Measure, error) {
	l := uitext.LocaleFrom(ctx)
	out := make([]*pb.Measure, len(ms))
	for i, m := range ms {
		out[i] = toMeasure(l, m)
	}
	if err := applyEvidence(ctx, src, ms, func(i int) []*pb.ContentRef { return out[i].Contents }, nil); err != nil {
		return nil, err
	}
	return out, nil
}

func adminMeasuresWith(ctx context.Context, src ContentSource, ms []model.Measure, withBodies bool) ([]*adminpb.Measure, error) {
	out := toAdminMeasures(ms)
	var bodies func(int, EvidenceKey, Evidence)
	if withBodies {
		bodies = func(i int, key EvidenceKey, e Evidence) {
			out[i].ContentBodies = append(out[i].ContentBodies, &adminpb.MeasureContentBody{
				Kind: rpc.EnumToProto[pb.ContentKind](key.Kind), Id: key.ID.String(), Body: e.Body, ImageCount: e.ImageCount,
			})
		}
	}
	if err := applyEvidence(ctx, src, ms, func(i int) []*pb.ContentRef { return out[i].Contents }, bodies); err != nil {
		return nil, err
	}
	return out, nil
}

func adminMeasures(ctx context.Context, src ContentSource, ms []model.Measure) ([]*adminpb.Measure, error) {
	return adminMeasuresWith(ctx, src, ms, false)
}

func adminMeasure(ctx context.Context, src ContentSource, m model.Measure) (*adminpb.Measure, error) {
	out, err := adminMeasuresWith(ctx, src, []model.Measure{m}, true)
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func sellerMeasure(ctx context.Context, src ContentSource, m model.Measure) (*pb.Measure, error) {
	out, err := sellerMeasures(ctx, src, []model.Measure{m})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}
