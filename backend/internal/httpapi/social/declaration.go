package social

import (
	"fmt"
	"slices"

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
	capability   seller.Capability
	exemptReason string
	delegated    *moddelegation.DelegatedMethod
}

func requires(c seller.Capability) declaration { return declaration{capability: c} }

func delegable(c seller.Capability, m moddelegation.DelegatedMethod) declaration {
	return declaration{capability: c, delegated: &m}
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
	notDelegableReason = "代行營運不提供這個動作：代行的貼文能力只有讀取、建立、修改、發布、下架與排程"
)

func exempt(reason string) declaration { return declaration{exemptReason: reason} }

const (
	buyerOnlyReason    = "只有買家身分能做的動作（店家沒有對應的動作），沒有賣家能力可宣告"
	scheduleListReason = "social.ListPendingSchedules 只以 handler 推導的店家 ID 讀這家店待發布的排程（含代行排的，店主要能看見並取消），模組不檢查賣家能力；取消（CancelPostSchedule）才要 CapMarketing"
	byResourceReason   = "互動者由伺服器依資源歸屬推導（呼叫者此刻的店擁有該貼文或討論區時是店家，否則是買家）；是店家身分時模組才檢查賣家能力（seller.Authorize），不是則不查，所以無法靜態宣告"
)

var declarations = map[string]declaration{
	socialv1alpha1connect.SocialAppServiceCreatePostProcedure:            delegable(seller.CapMarketing, writeMethod(social.PostCreated{})),
	socialv1alpha1connect.SocialAppServiceUpdatePostProcedure:            delegable(seller.CapMarketing, writeMethod(social.PostUpdated{})),
	socialv1alpha1connect.SocialAppServicePublishPostProcedure:           delegable(seller.CapMarketing, writeMethod(social.PostPublished{})),
	socialv1alpha1connect.SocialAppServiceSchedulePostProcedure:          delegable(seller.CapMarketing, writeMethod(social.PostScheduled{})),
	socialv1alpha1connect.SocialAppServiceUnpublishPostProcedure:         delegable(seller.CapContentContract, writeMethod(social.PostUnpublished{})),
	socialv1alpha1connect.SocialAppServiceCancelPostScheduleProcedure:    requires(seller.CapMarketing),
	socialv1alpha1connect.SocialAppServiceListPendingSchedulesProcedure:  exempt(scheduleListReason),
	socialv1alpha1connect.SocialAppServiceDeletePostProcedure:            requires(seller.CapContentContract),
	socialv1alpha1connect.SocialAppServiceGetMyPostProcedure:             delegable(seller.CapContentContract, postRead),
	socialv1alpha1connect.SocialAppServiceListMyPostsProcedure:           delegable(seller.CapContentContract, postRead),
	socialv1alpha1connect.SocialAppServiceListStoreCommentsProcedure:     requires(seller.CapContentContract),
	socialv1alpha1connect.SocialAppServiceGetStoreSocialSummaryProcedure: delegable(seller.CapContentContract, postRead),

	socialv1alpha1connect.SocialAppServiceListMySanctionsProcedure:     exempt(buyerOnlyReason),
	socialv1alpha1connect.SocialAppServiceListMyHiddenContentProcedure: exempt(buyerOnlyReason),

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
		if d.exemptReason != "" {
			excluded[p] = d.exemptReason
		}
	}
	return httpdelegation.Declaration{Service: serviceDescriptor(), Methods: methods, NotDelegable: excluded}
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_social_v1alpha1_social_proto.Services().ByName("SocialAppService")
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/social", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case (d.capability == "") == (d.exemptReason == ""):
			return "的宣告必須是一個能力或一個有理由的豁免"
		case d.delegated != nil && d.capability == "":
			return "的代行宣告必須搭配賣家能力"
		case d.delegated != nil && (!d.delegated.Capability.Valid() || d.delegated.Action == "" || d.delegated.Resource == ""):
			return "的代行宣告必須是存在的代行能力、稽核動作與資源種類"
		case d.capability != "" && !slices.Contains(seller.Capabilities(), d.capability):
			return "宣告了不存在的能力 " + string(d.capability)
		}
		return ""
	})
}
