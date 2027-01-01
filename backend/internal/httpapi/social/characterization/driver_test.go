package characterization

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

type BlockedBuyer struct {
	BuyerID string
	Deleted bool
}
