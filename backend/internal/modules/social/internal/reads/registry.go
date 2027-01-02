package reads

import (
	"time"
	"uuid"

	. "github.com/go-jet/jet/v2/postgres"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Entry struct {
	Name string

	Build func(v visibility.Viewer) Statement

	Row any

	Keyset bool
}

var (
	sampleNow   = time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	sampleID    = uuid.UUID{0x01, 0x8f, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 0x01}
	sampleID2   = uuid.UUID{0x01, 0x8f, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 0x02}
	sampleStore = ids.MustParse[ids.StoreID]("018f0000-0000-7000-8000-000000000007")
	sampleID3   = uuid.UUID{0x01, 0x8f, 0, 0, 0, 0, 0x70, 0, 0x80, 0, 0, 0, 0, 0, 0, 0x03}
	samplePost  = PostPage{AfterPublished: sampleNow, AfterID: sampleID, Limit: 51}
	sampleCmt   = CommentPage{AfterCreated: sampleNow, AfterID: sampleID, Limit: 51}
)

func Registry() []Entry {
	return []Entry{
		{Name: "GetPublicPost", Row: PostRow{}, Build: func(v visibility.Viewer) Statement { return GetPublicPost(sampleID, sampleNow, v) }},
		{Name: "PostIsPublic", Row: BoolRow{}, Build: func(v visibility.Viewer) Statement { return PostIsPublic(sampleID, sampleNow, v) }},
		{Name: "PublicPostIDs", Row: IDRow{}, Build: func(visibility.Viewer) Statement { return PublicPostIDs([]uuid.UUID{sampleID, sampleID2}, sampleNow) }},
		{Name: "ListFeedPosts", Row: PostRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement { return ListFeedPosts(sampleNow, v, samplePost) }},
		{Name: "ListStorePublicPosts", Row: PostRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement {
			return ListStorePublicPosts(sampleStore, sampleNow, v, samplePost)
		}},
		{Name: "ListHashtagPosts", Row: PostRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement { return ListHashtagPosts("organic", sampleNow, v, samplePost) }},
		{Name: "TopPosts", Row: PostRow{}, Build: func(v visibility.Viewer) Statement { return TopPosts(sampleNow, v, 30, 5) }},
		{Name: "SuggestHashtags", Row: HashtagCountRow{}, Build: func(visibility.Viewer) Statement { return SuggestHashtags("org%", sampleNow, 10) }},
		{Name: "TrendingHashtags", Row: HashtagCountRow{}, Build: func(visibility.Viewer) Statement {
			return TrendingHashtags(sampleNow.AddDate(0, 0, -7), sampleNow, sampleNow, 20)
		}},
		{Name: "ListTopLevelComments", Row: CommentRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement { return ListTopLevelComments(sampleID, sampleNow, v, sampleCmt) }},
		{Name: "ListOwnerTopLevelComments", Row: CommentRow{}, Keyset: true, Build: func(visibility.Viewer) Statement { return ListOwnerTopLevelComments(sampleID, sampleStore, sampleCmt) }},
		{Name: "ListStoreTopLevelComments", Row: CommentRow{}, Keyset: true, Build: func(visibility.Viewer) Statement { return ListStoreTopLevelComments(sampleStore, nil, sampleCmt) }},
		{Name: "ListStoreUnrepliedComments", Row: CommentRow{}, Keyset: true, Build: func(visibility.Viewer) Statement {
			return ListStoreUnrepliedComments(sampleStore, &sampleID, sampleCmt)
		}},
		{Name: "ListReplies", Row: CommentRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement { return ListReplies(sampleID, sampleNow, v, sampleCmt) }},
		{Name: "ListOwnerReplies", Row: CommentRow{}, Keyset: true, Build: func(visibility.Viewer) Statement { return ListOwnerReplies(sampleID, sampleStore, sampleCmt) }},
		{Name: "ReadableCommentPost", Row: StoreIDRow{}, Build: func(v visibility.Viewer) Statement { return ReadableCommentPost(sampleID, sampleNow, v) }},
		{Name: "ReplyTargetIsReadable", Row: BoolRow{}, Build: func(v visibility.Viewer) Statement { return ReplyTargetIsReadable(sampleID, sampleID2, sampleID3, v) }},
		{Name: "CommentThreadIsListed", Row: BoolRow{}, Build: func(v visibility.Viewer) Statement { return CommentThreadIsListed(sampleID, sampleID2, v) }},
		{Name: "ReadableForumEntry", Row: StoreIDRow{}, Build: func(v visibility.Viewer) Statement { return ReadableForumEntry(sampleID, sampleNow, v) }},
		{Name: "CommentIsHidden", Row: BoolRow{}, Build: func(visibility.Viewer) Statement { return CommentIsHidden(sampleID) }},
		{Name: "CommentState", Row: StateRow{}, Build: func(visibility.Viewer) Statement { return CommentState(sampleID) }},
		{Name: "ForumEntryState", Row: StateRow{}, Build: func(visibility.Viewer) Statement { return ForumEntryState(sampleID) }},
		{Name: "ListTopLevelForumEntries", Row: EntryRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement {
			return ListTopLevelForumEntries(sampleStore, sampleNow, v, sampleCmt)
		}},
		{Name: "GetForumThreadTop", Row: EntryRow{}, Build: func(v visibility.Viewer) Statement { return GetForumThreadTop(sampleStore, sampleID, sampleNow, v) }},
		{Name: "ForumThreadsReadable", Row: EntryRow{}, Build: func(visibility.Viewer) Statement {
			return ForumThreadsReadable([]uuid.UUID{sampleID, sampleID2}, sampleNow)
		}},
		{Name: "ListForumReplies", Row: EntryRow{}, Keyset: true, Build: func(v visibility.Viewer) Statement { return ListForumReplies(sampleID, sampleNow, v, sampleCmt) }},
		{Name: "ForumReplyTargetIsReadable", Row: BoolRow{}, Build: func(v visibility.Viewer) Statement {
			return ForumReplyTargetIsReadable(sampleID, sampleStore, sampleID3, v)
		}},
		{Name: "ForumEntryIsHidden", Row: BoolRow{}, Build: func(visibility.Viewer) Statement { return ForumEntryIsHidden(sampleID) }},
		{Name: "ForumIsReadable", Row: BoolRow{}, Build: func(v visibility.Viewer) Statement { return ForumIsReadable(sampleStore, sampleNow, v) }},
		{Name: "GetCommentOwner", Row: OwnerRow{}, Build: func(visibility.Viewer) Statement { return GetCommentOwner(sampleID, sampleNow) }},
		{Name: "GetForumEntryOwner", Row: OwnerRow{}, Build: func(visibility.Viewer) Statement { return GetForumEntryOwner(sampleID, sampleNow) }},
		{Name: "ReadableCommentAuthor", Row: AuthorRow{}, Build: func(v visibility.Viewer) Statement { return ReadableCommentAuthor(sampleID, sampleNow, v.BuyerID) }},
		{Name: "OwnerCommentAuthor", Row: AuthorRow{}, Build: func(visibility.Viewer) Statement { return OwnerCommentAuthor(sampleID, sampleStore) }},
		{Name: "ReadableForumEntryAuthor", Row: AuthorRow{}, Build: func(v visibility.Viewer) Statement { return ReadableForumEntryAuthor(sampleID, sampleNow, v.BuyerID) }},
		{Name: "OwnerForumEntryAuthor", Row: AuthorRow{}, Build: func(visibility.Viewer) Statement { return OwnerForumEntryAuthor(sampleID, sampleStore) }},
		{Name: "ListPostsAwaitingNotice", Row: PostNoticeRow{}, Keyset: true, Build: func(visibility.Viewer) Statement {
			return ListPostsAwaitingNotice(sampleNow, sampleNow.AddDate(0, 0, -7), NoticePage{AfterPublished: sampleNow, AfterID: sampleID, Limit: 100})
		}},
		{Name: "PostAwaitingNotice", Row: PostNoticeRow{}, Build: func(visibility.Viewer) Statement {
			return PostAwaitingNotice(sampleID, sampleNow, sampleNow.AddDate(0, 0, -7))
		}},
		{Name: "GetPostOwner", Row: PostOwnerRow{}, Build: func(visibility.Viewer) Statement { return GetPostOwner(sampleID, sampleNow) }},
		{Name: "RecountPostStatsBatch", Row: PostDriftRow{}, Build: func(visibility.Viewer) Statement { return RecountPostStatsBatch(sampleID, sampleID2) }},
		{Name: "RecountCommentStatsBatch", Row: CommentDriftRow{}, Build: func(visibility.Viewer) Statement { return RecountCommentStatsBatch(sampleID, sampleID2) }},
		{Name: "RecountForumEntryStatsBatch", Row: EntryDriftRow{}, Build: func(visibility.Viewer) Statement { return RecountForumEntryStatsBatch(sampleID, sampleID2) }},
	}
}
