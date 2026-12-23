package model

import (
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
)

const (
	MaxPostBodyRunes    = 2200
	MaxCommentBodyRunes = 2200

	MaxHideReasonRunes = 500

	MaxSourceRefRunes = 200

	PreviewMaxRunes = 100
)

const (
	DefaultPageSize int32 = 20
	MaxPageSize     int32 = 50
)

const (
	MaxTrendingWindow     = 30 * 24 * time.Hour
	DefaultTrendingWindow = MaxTrendingWindow
)

const MaxTopPosts = 30

type PostStatus string

const (
	StatusDraft       PostStatus = "DRAFT"
	StatusPublished   PostStatus = "PUBLISHED"
	StatusUnpublished PostStatus = "UNPUBLISHED"
)

func PostStatusValues() []PostStatus {
	return []PostStatus{StatusDraft, StatusPublished, StatusUnpublished}
}

type ActorKind string

const (
	ActorBuyer ActorKind = "BUYER"
	ActorStore ActorKind = "STORE"
)

func ActorKindValues() []ActorKind { return []ActorKind{ActorBuyer, ActorStore} }

type Actor struct {
	Kind ActorKind
	ID   int64
}

func ActorFrom(kind string, id int64) Actor { return Actor{Kind: ActorKind(kind), ID: id} }

type Caller struct {
	BuyerID int64
	Store   *seller.Store
}

func (c Caller) OwnsStore(storeID int64) bool {
	return c.Store != nil && c.Store.StoreID == storeID
}

func (c Caller) IsAuthor(a Actor) bool {
	switch a.Kind {
	case ActorBuyer:
		return c.BuyerID != 0 && c.BuyerID == a.ID
	case ActorStore:
		return c.Store != nil && c.Store.StoreID == a.ID
	}
	return false
}

type PostStats struct {
	Likes, Comments, Views, Shares int64
}

type Post struct {
	ID       uuid.UUID
	StoreID  int64
	Body     string
	ImageKey string

	ProductID *uuid.UUID
	Status    PostStatus

	PublishedAt *time.Time

	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
	Hashtags  []Hashtag
	Stats     PostStats

	TakedownMeasureID *uuid.UUID

	Readable bool

	PendingSchedule *PendingSchedule
}

type PendingSchedule struct {
	PublishAt time.Time
	By        ScheduleKind
}

type ScheduleRequest struct {
	PublishAt time.Time
	By        ScheduledBy
}

const StoreReadCapability = seller.CapContentContract

type StoreSummary struct {
	Posts     map[PostStatus]int64
	Scheduled map[PostStatus]int64
}

type Hashtag struct {
	Name    string
	Display string
}

type HashtagCount struct {
	Name  string
	Posts int64
}

type PostCursor struct {
	PublishedAt time.Time
	ID          uuid.UUID
}

type CreatedPostCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type AdminPostFilter struct{ TakenDown bool }

type PostPage struct {
	Posts []Post
	Next  *PostCursor
}

type CreatedPostPage struct {
	Posts []Post
	Next  *CreatedPostCursor
}

type CreatePostInput struct {
	Body       string
	ImageToken string
	ProductID  *uuid.UUID
	Hashtags   []string
	Publish    bool
	Schedule   *ScheduleRequest
}

type UpdatePostInput struct {
	PostID     uuid.UUID
	Version    int64
	Body       *string
	ImageToken string
	ClearImage bool
	SetProduct bool
	ProductID  *uuid.UUID
	Hashtags   *[]string
}

type CommentState string

const (
	CommentVisible CommentState = "VISIBLE"
	CommentDeleted CommentState = "DELETED"
	CommentHidden  CommentState = "HIDDEN"
)

type Comment struct {
	ID          uuid.UUID
	PostID      uuid.UUID
	ParentID    *uuid.UUID
	ReplyToID   *uuid.UUID
	State       CommentState
	Actor       Actor
	Body        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
	Likes       int64
	ReplyCount  int64
	LikedByMe   bool
	HiddenState *HiddenInfo

	StoreID int64

	PostReadable bool
}

type HiddenInfo struct {
	Category string
	Text     string
	HiddenAt time.Time
}

type CommentCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type CommentPage struct {
	Comments []Comment
	Next     *CommentCursor

	StoreID int64
}

type CommentInput struct {
	PostID    uuid.UUID
	Body      string
	ParentID  *uuid.UUID
	ReplyToID *uuid.UUID
	RequestID *uuid.UUID
}

type ForumInput struct {
	StoreID   int64
	Body      string
	ParentID  *uuid.UUID
	ReplyToID *uuid.UUID
	RequestID *uuid.UUID
}

func BodyText(b *string) string {
	if b == nil {
		return ""
	}
	return *b
}

func TruncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for count := 0; count < n; count++ {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}

type ForumEntry struct {
	ID         uuid.UUID
	StoreID    int64
	ParentID   *uuid.UUID
	ReplyToID  *uuid.UUID
	State      CommentState
	Actor      Actor
	Body       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int64
	ReplyCount int64

	Readable bool
}

type ForumPage struct {
	Entries []ForumEntry
	Next    *CommentCursor

	Readable bool
}

type TargetKind string

const (
	TargetComment    TargetKind = "COMMENT"
	TargetForumEntry TargetKind = "FORUM_ENTRY"
	TargetPost       TargetKind = "POST"
)

type Target struct {
	Kind TargetKind
	ID   uuid.UUID
}

type HideInput struct {
	Target    Target
	Category  string
	Text      string
	SourceRef string
	AdminID   int64
}

type RestoreInput struct {
	Target  Target
	AdminID int64
	Reason  string

	SourceRef string
}

type Hide struct {
	ID         uuid.UUID
	Target     Target
	Category   string
	Text       string
	SourceRef  string
	AdminID    int64
	HiddenAt   time.Time
	RestoredAt *time.Time

	Created bool
}

type SanctionKind string

const SanctionWarning SanctionKind = "WARNING"

func SanctionKindValues() []SanctionKind { return []SanctionKind{SanctionWarning} }

type WarnInput struct {
	BuyerID   int64
	Category  string
	Text      string
	SourceRef string
	AdminID   int64
}

type Sanction struct {
	ID        uuid.UUID
	BuyerID   int64
	Kind      SanctionKind
	Category  string
	Text      string
	SourceRef string
	AdminID   int64
	CreatedAt time.Time
}

type SanctionCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c SanctionCursor) Valid() bool { return !c.CreatedAt.IsZero() && c.ID != uuid.UUID{} }

type SanctionPage struct {
	Sanctions []Sanction
	Next      *SanctionCursor
}

type HiddenContent struct {
	HideID    uuid.UUID
	Target    Target
	PostID    *uuid.UUID
	StoreID   *int64
	Body      string
	CreatedAt time.Time
	Category  string
	Text      string
	HiddenAt  time.Time
}

type HiddenCursor struct {
	HiddenAt time.Time
	HideID   uuid.UUID
}

func (c HiddenCursor) Valid() bool { return !c.HiddenAt.IsZero() && c.HideID != uuid.UUID{} }

type HiddenPage struct {
	Items []HiddenContent
	Next  *HiddenCursor
}

type ContentOwner struct {
	Exists   bool
	Author   Actor
	StoreID  int64
	Readable bool
}

type EvidenceContent struct {
	Exists     bool
	Author     Actor
	StoreID    int64
	Readable   bool
	Body       string
	MediaRefs  []string
	AuthoredAt time.Time
	PostID     uuid.UUID
	ThreadID   uuid.UUID
}

type ContentAuthor struct {
	Found   bool
	Author  Actor
	StoreID int64
}

type ForumThreadView struct {
	Top     ForumEntry
	Replies ForumPage
}

type ForumThread struct {
	StoreID  int64
	ThreadID uuid.UUID
}

type LinkAvailability struct {
	Posts   map[uuid.UUID]bool
	Threads map[ForumThread]bool
}

func RequestHash(parts ...string) []byte {
	return idempotency.Hash(parts...)
}

func OptionalInt(v *int64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatInt(*v, 10)
}

func OptionalID(id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	return id.String()
}
