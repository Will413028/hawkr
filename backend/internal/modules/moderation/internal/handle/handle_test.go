package handle

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func violation(a model.Action) model.DecideInput {
	return model.DecideInput{
		CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(3), Action: "/test/Decide"}, Decision: model.DecisionViolation, Category: policy.Spam, Severity: string(sanction.SeverityValues()[0]), Action: a, Text: "理由", UntilLifted: a.HasPeriod(),
	}
}

func TestValidateViolationShapes(t *testing.T) {
	for _, a := range model.Actions() {
		if _, err := Validate(violation(a)); err != nil {
			t.Errorf("%s：合法的輸入被拒絕：%v", a, err)
		}
	}
	noAction := model.DecideInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(3), Action: "/test/Decide"}, Decision: model.DecisionViolation, Note: "說明"}
	if _, err := Validate(noAction); err != nil {
		t.Errorf("違規但不帶處置：%v", err)
	}
	for name, mutate := range map[string]func(*model.DecideInput){
		"類別":   func(in *model.DecideInput) { in.Category = policy.Spam },
		"嚴重度":  func(in *model.DecideInput) { in.Severity = "LOW" },
		"理由":   func(in *model.DecideInput) { in.Text = "x" },
		"期限":   func(in *model.DecideInput) { in.UntilLifted = true },
		"說明太長": func(in *model.DecideInput) { in.Note = strings.Repeat("字", model.MaxDecisionNoteRunes+1) },
	} {
		in := noAction
		mutate(&in)
		if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("沒有處置卻帶%s：%v", name, err)
		}
	}
	ends := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, a := range []model.Action{model.ActionRestrict, model.ActionBan} {
		for name, mutate := range map[string]func(*model.DecideInput){
			"沒有期限":   func(in *model.DecideInput) { in.UntilLifted = false },
			"兩種期限都填": func(in *model.DecideInput) { in.EndsAt = &ends },
		} {
			in := violation(a)
			mutate(&in)
			if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Errorf("%s %s：%v", a, name, err)
			}
		}
	}
	for _, a := range []model.Action{model.ActionBuyerTakedown, model.ActionWarn, model.ActionTakedown} {
		in := violation(a)
		in.EndsAt = &ends
		if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s 帶了期限：%v", a, err)
		}
	}
	bad := map[string]func(*model.DecideInput){
		"沒有案件":  func(in *model.DecideInput) { in.CaseID = ids.CaseID{} },
		"版本為零":  func(in *model.DecideInput) { in.Version = 0 },
		"沒有處置":  func(in *model.DecideInput) { in.Action = "" },
		"處置不認得": func(in *model.DecideInput) { in.Action = "DISMISS" },
		"沒有類別":  func(in *model.DecideInput) { in.Category = "" },
		"OTHER": func(in *model.DecideInput) { in.Category = policy.Other },
		"商品類別":  func(in *model.DecideInput) { in.Category = policy.Counterfeit },
		"理由空白":  func(in *model.DecideInput) { in.Text = " 　 " },
		"理由太長":  func(in *model.DecideInput) { in.Text = strings.Repeat("字", 2001) },
	}
	for name, mutate := range bad {
		in := violation(model.ActionWarn)
		mutate(&in)
		if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	for name, mutate := range map[string]func(*model.DecideInput){
		"沒有嚴重度":  func(in *model.DecideInput) { in.Severity = "" },
		"嚴重度不認得": func(in *model.DecideInput) { in.Severity = "SEVERE" },
	} {
		for _, a := range model.Actions() {
			in := violation(a)
			mutate(&in)
			if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Errorf("%s %s：%v", a, name, err)
			}
		}
	}
}

func TestValidateLimitsAStatementLikeAMeasureStatement(t *testing.T) {
	in := model.DecideInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/test/Decide"}, Decision: model.DecisionViolation,
		Action: model.ActionWarn, Category: policy.Spam, Severity: string(sanction.SeverityValues()[0]), Text: strings.Repeat("字", 2000)}
	for _, a := range []model.Action{model.ActionWarn, model.ActionBuyerTakedown, model.ActionTakedown} {
		in.Action = a
		if _, err := Validate(in); err != nil {
			t.Errorf("%s 2000 字：%v", a, err)
		}
		long := in
		long.Text += "字"
		if _, err := Validate(long); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s 2001 字：%v", a, err)
		}
	}
}

func TestValidateWiringErrorsAreUnclassified(t *testing.T) {
	base := model.DecideInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/test/Decide"}, Decision: model.DecisionNoViolation}
	for name, mutate := range map[string]func(*model.DecideInput){
		"沒有管理員":        func(in *model.DecideInput) { in.Actor.AdminID = idfixture.Admin(0) },
		"沒有 procedure": func(in *model.DecideInput) { in.Actor.Action = "" },
	} {
		in := base
		mutate(&in)
		_, err := Validate(in)
		if err == nil || apperr.KindOf(err) == apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestValidateNoViolationCarriesNothingElse(t *testing.T) {
	ok := model.DecideInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 2, Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/test/Decide"}, Decision: model.DecisionNoViolation}
	if _, err := Validate(ok); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*model.DecideInput){
		"類別": func(in *model.DecideInput) { in.Category = policy.Spam },
		"處置": func(in *model.DecideInput) { in.Action = model.ActionWarn },
		"理由": func(in *model.DecideInput) { in.Text = "x" },
	} {
		in := ok
		mutate(&in)
		if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("不違規帶了%s：%v", name, err)
		}
	}
	in := ok
	in.Decision = ""
	if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("空的決定：%v", err)
	}
}

func TestValidateMissingActionIsAWiringErrorNotUserInput(t *testing.T) {
	in := violation(model.ActionWarn)
	in.Actor.Action = ""
	if _, err := Validate(in); err == nil || apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("沒有 procedure 名稱預期未分類的內部錯誤：%v", err)
	}
}

func TestCheckTakedownStoreUsesTheSnapshotStore(t *testing.T) {
	owner := func(author ids.StoreID, store ids.StoreID) social.ContentOwner {
		return social.ContentOwner{Author: social.Actor{Kind: social.ActorStore, ID: author.UUID()}, StoreID: store}
	}
	if err := CheckTakedownStore(owner(idfixture.Store(5), idfixture.Store(5)), idfixture.Store(5)); err != nil {
		t.Fatalf("作者與歸屬都是快照店家：%v", err)
	}
	for name, c := range map[string]struct {
		o social.ContentOwner
		s ids.StoreID
	}{
		"現在的作者不是快照店家": {owner(idfixture.Store(6), idfixture.Store(6)), idfixture.Store(5)},
		"歸屬不是快照店家":    {owner(idfixture.Store(5), idfixture.Store(6)), idfixture.Store(5)},
		"快照沒有店家":      {owner(idfixture.Store(5), idfixture.Store(5)), ids.StoreID{}},
		"兩邊都沒有店家":     {owner(ids.StoreID{}, ids.StoreID{}), ids.StoreID{}},
		"作者是買家":       {social.ContentOwner{Author: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Store(5).UUID()}, StoreID: idfixture.Store(5)}, idfixture.Store(5)},
	} {
		if err := CheckTakedownStore(c.o, c.s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestCheckConclusionNeedsARecordOrAnEffectiveCreatedMeasure(t *testing.T) {
	enforced := model.CaseFinding{Category: policy.Spam, Enforced: true}
	revoked := model.CaseFinding{Category: policy.Spam}
	measure := func(relation model.CaseRelation, state sanction.MeasureState) model.CaseMeasure {
		return model.CaseMeasure{Relation: relation, State: string(state), Category: policy.Hate}
	}
	for name, c := range map[string]struct {
		decision model.Decision
		findings []model.CaseFinding
		measures []model.CaseMeasure
		ok       bool
	}{
		"違規有生效的認定":        {model.DecisionViolation, []model.CaseFinding{enforced}, nil, true},
		"違規只有撤銷的認定":       {model.DecisionViolation, []model.CaseFinding{revoked}, nil, false},
		"違規沒有任何記錄":        {model.DecisionViolation, nil, nil, false},
		"違規有沿用的處分":        {model.DecisionViolation, nil, []model.CaseMeasure{measure(model.RelationReused, sanction.StateIssued)}, true},
		"違規只有連上的處分":       {model.DecisionViolation, nil, []model.CaseMeasure{measure(model.RelationLinked, sanction.StateActive)}, false},
		"違規沿用的處分已撤銷":      {model.DecisionViolation, nil, []model.CaseMeasure{measure(model.RelationReused, sanction.StateRevoked)}, false},
		"未違規沒有任何處分":       {model.DecisionNoViolation, nil, nil, true},
		"未違規而本案建立的處分生效":   {model.DecisionNoViolation, nil, []model.CaseMeasure{measure(model.RelationCreated, sanction.StateActive)}, false},
		"未違規而本案建立的處分已撤銷":  {model.DecisionNoViolation, nil, []model.CaseMeasure{measure(model.RelationCreated, sanction.StateRevoked)}, true},
		"未違規而本案只有連上的直接處分": {model.DecisionNoViolation, nil, []model.CaseMeasure{measure(model.RelationLinked, sanction.StateActive)}, true},
		"未違規而本案只有沿用的處分":   {model.DecisionNoViolation, nil, []model.CaseMeasure{measure(model.RelationReused, sanction.StateIssued)}, true},
	} {
		err := checkConclusion(c.decision, c.findings, c.measures)
		if c.ok && err != nil || !c.ok && apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestViolationCategoriesAreTheDistinctEnforcedAndReusedOnes(t *testing.T) {
	got := violationCategories(
		[]model.CaseFinding{{Category: policy.Hate, Enforced: true}, {Category: policy.Hate, Enforced: true}, {Category: policy.Fraud}},
		[]model.CaseMeasure{
			{Relation: model.RelationReused, State: string(sanction.StateIssued), Category: policy.Spam},
			{Relation: model.RelationLinked, State: string(sanction.StateActive), Category: policy.Privacy},
		},
	)
	want := []policy.Category{}
	for _, c := range policy.Values() {
		if c == policy.Hate || c == policy.Spam {
			want = append(want, c)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("類別 = %v，預期 %v", got, want)
	}
}

func TestValidateTakesASubmissionOnlyForATakedown(t *testing.T) {
	in := model.DecideInput{
		CaseID: ids.New[ids.CaseID](uuid.NewV7), Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/test/Decide"}, Decision: model.DecisionViolation,
		Action: model.ActionTakedown, Category: policy.Counterfeit, Severity: string(sanction.SeverityValues()[0]), Text: "理由",
		Submission: &model.SubmissionRef{ReportID: ids.New[ids.ReportID](uuid.NewV7)},
	}
	if _, err := Validate(in); err != nil {
		t.Fatal(err)
	}
	in.Action, in.Category = model.ActionWarn, policy.Spam
	if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("下架以外不能指定送出：%v", err)
	}
	in = model.DecideInput{CaseID: in.CaseID, Version: 1, Actor: in.Actor, Decision: model.DecisionNoViolation, Submission: in.Submission}
	if _, err := Validate(in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不違規不能指定送出：%v", err)
	}
}
