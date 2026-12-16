package characterization

import (
	"context"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
)

type PostInput struct {
	Content string
	Tags    []string
	Image   string
}

type Post struct {
	ID           string
	SellerID     string
	Content      string
	Tags         []string
	Status       string
	HiddenReason string
	ViewCount    int
	ShareCount   int
	CommentCount int
	LikeCount    int
	Liked        bool
}

type Comment struct {
	ID        string
	PostID    string
	ParentID  string
	ReplyToID string
	Content   string
	Role      string
	UserName  string
	IsMine    bool
	Liked     bool
	State     string
	Replies   []Comment
}

type ForumEntry struct {
	ID         string
	SellerID   string
	ParentID   string
	Content    string
	UserName   string
	IsMine     bool
	ReplyCount int
}

type TagCount struct {
	Name  string
	Count int
}

type Page[T any] struct {
	Items []T
	Total int
}

type Driver interface {
	CreatePost(ctx context.Context, c ch.Caller, in PostInput) (Post, error)
	UpdatePost(ctx context.Context, c ch.Caller, id string, in PostInput) (Post, error)
	PublishPost(ctx context.Context, c ch.Caller, id string) error
	UnpublishPost(ctx context.Context, c ch.Caller, id string) error
	DeletePost(ctx context.Context, c ch.Caller, id string) error

	GetMyPost(ctx context.Context, c ch.Caller, id string) (Post, error)
	ListMyPosts(ctx context.Context, c ch.Caller, status string) ([]Post, error)

	GetPost(ctx context.Context, c ch.Caller, id string) (Post, error)

	ViewPost(ctx context.Context, c ch.Caller, id string) error
	ListPosts(ctx context.Context, c ch.Caller, tag string) ([]Post, error)
	ListSellerPosts(ctx context.Context, c ch.Caller, sellerID string, page, pageSize int) (Page[Post], error)
	ToggleLike(ctx context.Context, c ch.Caller, postID string) (bool, error)

	Share(ctx context.Context, c ch.Caller, postID string) (int, error)

	ModeratePost(ctx context.Context, c ch.Caller, postID string, hide bool, reason string) error

	CreateComment(ctx context.Context, c ch.Caller, postID, content string) (Comment, error)

	ReplyComment(ctx context.Context, c ch.Caller, postID, parentID, replyToID, content string) (Comment, error)
	UpdateComment(ctx context.Context, c ch.Caller, id, content string) (Comment, error)
	DeleteComment(ctx context.Context, c ch.Caller, id string) error
	ToggleCommentLike(ctx context.Context, c ch.Caller, id string) (bool, error)
	ListComments(ctx context.Context, c ch.Caller, postID string) ([]Comment, error)
	ListReplies(ctx context.Context, c ch.Caller, commentID string) ([]Comment, error)

	CreateForumEntry(ctx context.Context, c ch.Caller, sellerID, content string) (ForumEntry, error)
	ReplyForumEntry(ctx context.Context, c ch.Caller, id, content string) (ForumEntry, error)
	UpdateForumEntry(ctx context.Context, c ch.Caller, id, content string) (ForumEntry, error)
	DeleteForumEntry(ctx context.Context, c ch.Caller, id string) error
	ListForum(ctx context.Context, c ch.Caller, sellerID string) ([]ForumEntry, error)
	ListForumReplies(ctx context.Context, c ch.Caller, id string) ([]ForumEntry, error)

	SuggestTags(ctx context.Context, c ch.Caller, q string) ([]TagCount, error)
	TrendingTags(ctx context.Context, c ch.Caller) ([]TagCount, error)

	BlockAuthor(ctx context.Context, c ch.Caller, commentID string) (bool, error)

	BlockStore(ctx context.Context, c ch.Caller, sellerID string) (bool, error)
	UnblockStore(ctx context.Context, c ch.Caller, sellerID string) (bool, error)

	SellerBlockAuthor(ctx context.Context, c ch.Caller, commentID string) (bool, error)

	SellerBlockedBuyers(ctx context.Context, c ch.Caller) ([]BlockedBuyer, error)
	SellerUnblockBuyer(ctx context.Context, c ch.Caller, buyerID string) (bool, error)
}

type BlockedBuyer struct {
	BuyerID string
	Deleted bool
}
