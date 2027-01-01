package intake

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func partyOf(kind social.ActorKind, id uuid.UUID) registry.Party {
	switch kind {
	case social.ActorBuyer:
		return registry.Party{Side: model.AudienceBuyer, ID: id}
	case social.ActorStore:
		return registry.Party{Side: model.AudienceStore, ID: id}
	default:
		return registry.Party{ID: id}
	}
}

func (s *Service) OnCommentCreated(ctx context.Context, e social.CommentCreated) error {
	return s.Accept(ctx, "comment_created", registry.CommentCreatedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, CommentID: e.CommentID, PostID: e.PostID, StoreID: e.StoreID, Actor: partyOf(e.Actor.Kind, e.Actor.ID),
	})
}

func (s *Service) OnCommentRepliedToBuyer(ctx context.Context, e social.CommentReplied) error {
	if e.ReplyToActor.Kind != social.ActorBuyer {
		return nil
	}
	return s.Accept(ctx, "comment_replied_buyer", registry.CommentRepliedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, CommentID: e.CommentID, PostID: e.PostID, StoreID: e.StoreID,
		ReplyTo: partyOf(e.ReplyToActor.Kind, e.ReplyToActor.ID), Actor: partyOf(e.Actor.Kind, e.Actor.ID),
	})
}

func (s *Service) OnCommentRepliedToStore(ctx context.Context, e social.CommentReplied) error {
	if e.ReplyToActor.Kind != social.ActorStore {
		return nil
	}
	return s.Accept(ctx, "comment_replied_store", registry.CommentRepliedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, CommentID: e.CommentID, PostID: e.PostID, StoreID: e.StoreID,
		ReplyTo: partyOf(e.ReplyToActor.Kind, e.ReplyToActor.ID), Actor: partyOf(e.Actor.Kind, e.Actor.ID),
	})
}

func (s *Service) OnCommentLikedBuyerAuthor(ctx context.Context, e social.CommentLiked) error {
	if e.Author.Kind != social.ActorBuyer {
		return nil
	}
	return s.Accept(ctx, "comment_liked_buyer", registry.CommentLikedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, CommentID: e.CommentID, PostID: e.PostID, StoreID: e.StoreID,
		Author: partyOf(e.Author.Kind, e.Author.ID), Actor: partyOf(e.Actor.Kind, e.Actor.ID),
	})
}

func (s *Service) OnCommentLikedStoreAuthor(ctx context.Context, e social.CommentLiked) error {
	if e.Author.Kind != social.ActorStore {
		return nil
	}
	return s.Accept(ctx, "comment_liked_store", registry.CommentLikedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, CommentID: e.CommentID, PostID: e.PostID, StoreID: e.StoreID,
		Author: partyOf(e.Author.Kind, e.Author.ID), Actor: partyOf(e.Actor.Kind, e.Actor.ID),
	})
}

func (s *Service) OnPostLiked(ctx context.Context, e social.PostLiked) error {
	return s.Accept(ctx, "post_liked", registry.PostLikedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, PostID: e.PostID, StoreID: e.StoreID, BuyerID: e.BuyerID,
	})
}

func (s *Service) OnPostVisible(ctx context.Context, e social.PostVisible) error {
	return s.Accept(ctx, "post_published", registry.PostPublishedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, PostID: e.PostID, StoreID: e.StoreID,
	})
}

func (s *Service) OnSellerFollowed(ctx context.Context, e buyer.SellerFollowed) error {
	return s.Accept(ctx, "store_followed", registry.StoreFollowedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, StoreID: e.StoreID, BuyerID: e.BuyerID,
	})
}

func (s *Service) OnReviewCreated(ctx context.Context, e review.ReviewCreated) error {
	return s.Accept(ctx, "review_created", registry.ReviewCreatedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, ReviewID: e.ReviewID, BuyerID: e.BuyerID, StoreID: e.StoreID, ProductID: e.ProductID,
	})
}

func (s *Service) OnRestockTargeted(ctx context.Context, e catalog.RestockTargeted) error {
	return s.Accept(ctx, "product_restocked", registry.ProductRestockedParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, BuyerID: e.BuyerID, ProductID: e.ProductID, ProductName: e.ProductName, ImageKey: e.ImageKey,
	})
}

func (s *Service) OnMessageSentToBuyer(ctx context.Context, e im.MessageSent) error {
	if e.SenderKind != im.PartyStore {
		return nil
	}
	return s.Accept(ctx, "chat_message_buyer", registry.ChatMessageParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, ConversationID: e.ConversationID, BuyerID: e.BuyerID, StoreID: e.StoreID,
	})
}

func (s *Service) OnMessageSentToStore(ctx context.Context, e im.MessageSent) error {
	if e.SenderKind != im.PartyBuyer {
		return nil
	}
	return s.Accept(ctx, "chat_message_store", registry.ChatMessageParams{
		EventID: e.EventID, OccurredAt: e.OccurredAt, ConversationID: e.ConversationID, BuyerID: e.BuyerID, StoreID: e.StoreID,
	})
}
