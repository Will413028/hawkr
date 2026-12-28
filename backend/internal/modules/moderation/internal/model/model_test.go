package model

import (
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestActionAllowedOnMatchesTheDocumentedMatrix(t *testing.T) {
	want := map[Action]map[TargetKind]bool{
		ActionWarn:     {TargetComment: true, TargetForumEntry: true, TargetBuyer: true, TargetReview: true, TargetChatMessage: true},
		ActionRestrict: {TargetComment: true, TargetForumEntry: true, TargetBuyer: true, TargetReview: true, TargetChatMessage: true},
		ActionBan:      {TargetComment: true, TargetForumEntry: true, TargetBuyer: true, TargetReview: true, TargetChatMessage: true},
		ActionTakedown: {TargetPost: true, TargetComment: true, TargetForumEntry: true, TargetChatMessage: true, TargetReviewReply: true, TargetProduct: true, TargetReview: true},
	}
	want[ActionBuyerTakedown] = map[TargetKind]bool{TargetComment: true, TargetForumEntry: true, TargetChatMessage: true, TargetReview: true}
	for _, a := range Actions() {
		for _, k := range TargetKinds() {
			if got := a.AllowedOn(k); got != want[a][k] {
				t.Errorf("%s 對 %s：%v，預期 %v", a, k, got, want[a][k])
			}
		}
	}
	if Action("").AllowedOn(TargetComment) || Action("DISMISS").AllowedOn(TargetComment) {
		t.Error("不認得的處置種類不能用在任何對象")
	}
}

func TestPostsAreNeverBuyerSanctionTargets(t *testing.T) {
	for _, a := range []Action{ActionBuyerTakedown, ActionWarn, ActionRestrict, ActionBan} {
		if a.AllowedOn(TargetPost) {
			t.Errorf("貼文的作者是店家，%s 不能用在貼文上", a)
		}
	}
}

func TestCategoryAllowedFollowsTheBranch(t *testing.T) {
	for _, c := range policy.Values() {
		for _, kind := range contentkind.Values() {
			if got, want := ActionTakedown.TakedownCategoryAllowed(c, kind), c.AppliesTo(kind); got != want {
				t.Errorf("下架 %s 對 %s：%v，預期 %v", c, kind, got, want)
			}
		}
		for _, a := range []Action{ActionBuyerTakedown, ActionWarn, ActionRestrict, ActionBan} {
			if got, want := a.BuyerContentCategoryAllowed(c), c.CommunityAssessable(); got != want {
				t.Errorf("%s %s：%v，預期 %v", a, c, got, want)
			}
		}
	}
	if ActionTakedown.TakedownCategoryAllowed(policy.Other, contentkind.Post) || ActionWarn.BuyerContentCategoryAllowed(policy.Other) || ActionWarn.BuyerContentCategoryAllowed("") {
		t.Error("OTHER 與空值不能當認定類別")
	}
	if ActionTakedown.BuyerContentCategoryAllowed(policy.Spam) || ActionWarn.TakedownCategoryAllowed(policy.Spam, contentkind.Post) ||
		!ActionWarn.BuyerContentCategoryAllowed(policy.SexualContent) || !ActionTakedown.TakedownCategoryAllowed(policy.SexualContent, contentkind.Product) || ActionTakedown.TakedownCategoryAllowed(policy.Counterfeit, contentkind.Post) {
		t.Error("類別適用範圍必須跟處置分支及目標內容種類一致")
	}
}

func TestOnlyACaseDecisionTakesDownAReviewBody(t *testing.T) {
	if !ActionTakedown.AllowedOn(TargetReview) || TargetReview.TakedownOutsideDecision() {
		t.Error("評價本文只能由案件決定下架，店家處分的直接下架不得指到它")
	}
}

func TestTargetShape(t *testing.T) {
	id := uuid.NewV7()
	for name, c := range map[string]struct {
		t     Target
		valid bool
	}{
		"留言":       {Target{Kind: TargetComment, ContentID: id}, true},
		"貼文":       {Target{Kind: TargetPost, ContentID: id}, true},
		"買家":       {Target{Kind: TargetBuyer, BuyerID: 42}, true},
		"留言沒有 ID":  {Target{Kind: TargetComment}, false},
		"留言帶買家":    {Target{Kind: TargetComment, ContentID: id, BuyerID: 1}, false},
		"買家帶內容 ID": {Target{Kind: TargetBuyer, BuyerID: 1, ContentID: id}, false},
		"買家 ID 為零": {Target{Kind: TargetBuyer}, false},
		"商品":       {Target{Kind: TargetProduct, ContentID: id}, true},
		"商品帶店家":    {Target{Kind: TargetProduct, ContentID: id, StoreID: 1}, false},
		"店家":       {Target{Kind: TargetStore, StoreID: 7}, true},
		"店家帶內容 ID": {Target{Kind: TargetStore, StoreID: 7, ContentID: id}, false},
		"不認得的種類":   {Target{Kind: "CHAT", ContentID: id}, false},
	} {
		if got := c.t.Validate(); got != c.valid {
			t.Errorf("%s：Validate = %v", name, got)
		}
		values := 0
		for _, set := range []bool{c.t.ContentIDPtr() != nil, c.t.BuyerIDPtr() != nil, c.t.StoreIDPtr() != nil} {
			if set {
				values++
			}
		}
		if c.valid && values != 1 {
			t.Errorf("%s：內容、買家、店家 ID 要恰好一個有值", name)
		}
	}
}

func TestOutcomeIsDerivedFromTheCaseDecision(t *testing.T) {
	v, n := string(DecisionViolation), string(DecisionNoViolation)
	for name, c := range map[string]struct {
		decision *string
		want     Outcome
	}{"進行中": {nil, OutcomeNone}, "違規": {&v, OutcomeViolation}, "不違規": {&n, OutcomeNoViolation}} {
		if got := OutcomeOf(c.decision); got != c.want {
			t.Errorf("%s：%s，預期 %s", name, got, c.want)
		}
	}
}

func TestEveryEvidenceOwnerOfASubmissionIsASnapshotOwnerWhoseHoldsExpire(t *testing.T) {
	for _, owner := range EvidenceOwners() {
		if !slices.Contains(preservation.SnapshotOwners(), preservation.Owner(strings.ToLower(string(owner)))) {
			t.Errorf("%s 的快照不在結案設到期日的擁有者裡", owner)
		}
	}
}
