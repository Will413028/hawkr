package social

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

var testAccess = map[string]rpc.Access{
	"/hawkr.social.v1alpha1.SocialAppService/CancelPostSchedule":      {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/CreateComment":           {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/CreateForumEntry":        {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/CreatePost":              {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/DeleteComment":           {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/DeleteForumEntry":        {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/DeletePost":              {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/GetMyPost":               {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/GetStoreSocialSummary":   {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/LikeComment":             {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/LikePost":                {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/ListMyPosts":             {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/ListStoreComments":       {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/PublishPost":             {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/SchedulePost":            {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/SharePost":               {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/UnlikeComment":           {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/UnlikePost":              {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/UnpublishPost":           {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialAppService/UpdateComment":           {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/UpdateForumEntry":        {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional},
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost":              {Identities: rpc.CallerStore},
	"/hawkr.social.v1alpha1.SocialPublicService/GetForumThread":       {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/GetPost":              {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/ListComments":         {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/ListForumEntries":     {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/ListPosts":            {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/RecordPostView":       {Identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTags":          {},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTrendingPosts": {Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, ViewerReadable: true},
	"/hawkr.social.v1alpha1.SocialPublicService/SuggestTrendingTags":  {},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}

func accessCtx(method string, ctx context.Context) context.Context {
	for procedure, access := range testAccess {
		if strings.HasSuffix(procedure, "/"+method) {
			return rpc.WithAccess(ctx, procedure, access)
		}
	}
	panic("no access declaration for " + method)
}
