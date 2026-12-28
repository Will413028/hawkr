package contentkind

import "slices"

type Kind string

const (
	Post       Kind = "POST"
	Comment    Kind = "COMMENT"
	ForumEntry Kind = "FORUM_ENTRY"

	ChatMessage Kind = "CHAT_MESSAGE"

	ReviewReply Kind = "REVIEW_REPLY"
	Product     Kind = "PRODUCT"

	Review Kind = "REVIEW"
	Buyer  Kind = "BUYER"
	Store  Kind = "STORE"
)

func Values() []Kind {
	return []Kind{Post, Comment, ForumEntry, ChatMessage, ReviewReply, Product, Review}
}

func Subjects() []Kind { return append(Values(), Buyer, Store) }

func (k Kind) StoreTakedown() bool {
	return slices.Contains([]Kind{Post, Comment, ForumEntry, ChatMessage, ReviewReply, Product}, k)
}

func (k Kind) Valid() bool { return slices.Contains(Values(), k) }

func (k Kind) Social() bool { return k == Post || k == Comment || k == ForumEntry }
