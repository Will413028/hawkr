package social

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type declaration struct {
	rpc.SellerAccess
	delegated *moddelegation.DelegatedMethod
}

func (d declaration) Invalid() string {
	switch {
	case d.delegated != nil && d.Capability == "":
		return "的代行宣告必須搭配賣家能力"
	case d.delegated != nil && (!d.delegated.Capability.Valid() || d.delegated.Action == "" || d.delegated.Resource == ""):
		return "的代行宣告必須是存在的代行能力、稽核動作與資源種類"
	}
	return d.SellerAccess.Invalid()
}

func requires(c seller.Capability) declaration {
	return declaration{SellerAccess: rpc.InModule(c)}
}

func delegable(c seller.Capability, m moddelegation.DelegatedMethod) declaration {
	return declaration{SellerAccess: rpc.InModule(c), delegated: &m}
}

func writeMethod(e any) moddelegation.DelegatedMethod {
	w, ok := moddelegation.PostWriteFor(e)
	if !ok {
		panic(fmt.Sprintf("httpapi/social：%T 不是代行會稽核的貼文寫入事件", e))
	}
	return postMethod(w.Capability, w.Action)
}

func postMethod(c moddelegation.Capability, a moddelegation.AuditAction) moddelegation.DelegatedMethod {
	return moddelegation.DelegatedMethod{Capability: c, Action: a, Resource: moddelegation.ResourcePost}
}

var (
	postRead           = postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead)
	createAndPublish   = postMethod(moddelegation.CapabilityPostsPublish, moddelegation.AuditPostCreate)
	notDelegableReason = "代行營運不提供這個動作：代行的貼文能力只有讀取、建立、修改、發布、下架、排程、取消排程與刪除"
)

func exempt(reason string) declaration { return declaration{SellerAccess: rpc.Exempt(reason)} }

const (
	buyerOnlyReason  = "只有買家身分能做的動作（店家沒有對應的動作），沒有賣家能力可宣告"
	publicReadReason = "公開的讀取與瀏覽計數：呼叫者的店家只用來決定觀看者看得到什麼、排除自己店的瀏覽，不以店家身分做動作，沒有賣家能力可宣告"
	anonymousReason  = "匿名的公開讀取，不讀呼叫者的店家"
	byResourceReason = "互動者由伺服器依資源歸屬推導（呼叫者此刻的店擁有該貼文或討論區時是店家，否則是買家）；是店家身分時模組才檢查賣家能力（seller.Authorize），不是則不查，所以無法靜態宣告"
)

var declarations = map[string]declaration{
	socialv1alpha1connect.SocialAppServiceCreatePostProcedure:            delegable(seller.CapMarketing, writeMethod(social.PostCreated{})),
	socialv1alpha1connect.SocialAppServiceUpdatePostProcedure:            delegable(seller.CapMarketing, writeMethod(social.PostUpdated{})),
	socialv1alpha1connect.SocialAppServicePublishPostProcedure:           delegable(seller.CapMarketing, writeMethod(social.PostPublished{})),
	socialv1alpha1connect.SocialAppServiceSchedulePostProcedure:          delegable(seller.CapMarketing, writeMethod(social.PostScheduled{})),
	socialv1alpha1connect.SocialAppServiceUnpublishPostProcedure:         delegable(seller.CapContentContract, writeMethod(social.PostUnpublished{})),
	socialv1alpha1connect.SocialAppServiceCancelPostScheduleProcedure:    delegable(seller.CapMarketing, writeMethod(social.PostUnscheduled{})),
	socialv1alpha1connect.SocialAppServiceDeletePostProcedure:            delegable(seller.CapContentContract, writeMethod(social.PostDeleted{})),
	socialv1alpha1connect.SocialAppServiceGetMyPostProcedure:             delegable(seller.CapContentContract, postRead),
	socialv1alpha1connect.SocialAppServiceListMyPostsProcedure:           delegable(seller.CapContentContract, postRead),
	socialv1alpha1connect.SocialAppServiceListStoreCommentsProcedure:     requires(seller.CapContentContract),
	socialv1alpha1connect.SocialAppServiceGetStoreSocialSummaryProcedure: delegable(seller.CapContentContract, postRead),

	socialv1alpha1connect.SocialAppServiceSharePostProcedure:        exempt(buyerOnlyReason),
	socialv1alpha1connect.SocialAppServiceLikePostProcedure:         exempt(buyerOnlyReason),
	socialv1alpha1connect.SocialAppServiceUnlikePostProcedure:       exempt(buyerOnlyReason),
	socialv1alpha1connect.SocialAppServiceLikeCommentProcedure:      exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceUnlikeCommentProcedure:    exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceCreateCommentProcedure:    exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceUpdateCommentProcedure:    exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceDeleteCommentProcedure:    exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceCreateForumEntryProcedure: exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceUpdateForumEntryProcedure: exempt(byResourceReason),
	socialv1alpha1connect.SocialAppServiceDeleteForumEntryProcedure: exempt(byResourceReason),
}

var publicDeclarations = map[string]declaration{
	socialv1alpha1connect.SocialPublicServiceGetForumThreadProcedure:       exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceGetPostProcedure:              exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceListCommentsProcedure:         exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceListForumEntriesProcedure:     exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceListPostsProcedure:            exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceRecordPostViewProcedure:       exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceSuggestTrendingPostsProcedure: exempt(publicReadReason),
	socialv1alpha1connect.SocialPublicServiceSuggestTagsProcedure:          exempt(anonymousReason),
	socialv1alpha1connect.SocialPublicServiceSuggestTrendingTagsProcedure:  exempt(anonymousReason),
}

var DelegatedDeclaration = delegatedDeclaration(declarations)

func delegatedDeclaration(table map[string]declaration) httpdelegation.Declaration {
	methods := map[string]moddelegation.DelegatedMethod{}
	excluded := map[string]string{}
	for p, d := range table {
		if d.delegated != nil {
			methods[p] = *d.delegated
			continue
		}
		excluded[p] = notDelegableReason
		if d.Exemption != "" {
			excluded[p] = d.Exemption
		}
	}
	return httpdelegation.Declaration{Service: serviceDescriptor(), Methods: methods, NotDelegable: excluded}
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations, publicDeclarations)
}

func publicServiceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_social_v1alpha1_social_proto.Services().ByName("SocialPublicService")
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_social_v1alpha1_social_proto.Services().ByName("SocialAppService")
}
