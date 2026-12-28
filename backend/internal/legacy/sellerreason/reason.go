package sellerreason

import (
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var legacyText = uitext.For(uitext.ZhTW)

type Class int

const (
	None Class = iota

	Admin

	Governance
)

func Classify(sanctions *seller.Sanctions) (Class, error) {
	if sanctions == nil {
		return None, errNotDerived
	}
	class := None
	for _, m := range sanctions.Restrictions {
		switch {
		case m.Kind == seller.RestrictionTerminated:
			return Admin, nil
		case m.Kind != seller.RestrictionSuspended:
			return None, fmt.Errorf("sellerreason：不認得的措施種類 %q", m.Kind)
		}
		switch m.Basis {
		case moderation.BasisRisk:
			return Admin, nil
		case moderation.BasisViolation:
			class = Governance
		case moderation.BasisContract:
			return None, fmt.Errorf("sellerreason：停權措施 %s 的依據不可能是契約條款", m.SourceID)
		default:
			return None, fmt.Errorf("sellerreason：不認得的措施依據 %q", m.Basis)
		}
	}
	return class, nil
}

var errNotDerived = errors.New("sellerreason：店家沒有推導過停權狀態")

const adminCode = "9603"

func Of(sanctions *seller.Sanctions) (code, label string, err error) {
	if sanctions == nil {
		return "", "", errNotDerived
	}
	for _, m := range sanctions.Restrictions {
		if m.Kind != seller.RestrictionTerminated {
			continue
		}
		if m.TerminationGround == nil {
			return "", "", fmt.Errorf("sellerreason：終止合作 %s 沒有事由", m.SourceID)
		}
		label, ok := legacyText.ModerationTerminationGround(string(*m.TerminationGround))
		if !ok {
			return "", "", fmt.Errorf("sellerreason：不認得的終止事由 %q", *m.TerminationGround)
		}
		return adminCode, label.String(), nil
	}
	for _, m := range sanctions.Restrictions {
		if m.Basis != moderation.BasisRisk {
			continue
		}
		if m.RiskGround == nil {
			return "", "", fmt.Errorf("sellerreason：風險措施 %s 沒有風險類型", m.SourceID)
		}
		label, ok := legacyText.ModerationRiskGround(string(*m.RiskGround))
		if !ok {
			return "", "", fmt.Errorf("sellerreason：不認得的風險類型 %q", *m.RiskGround)
		}
		return adminCode, label.String(), nil
	}
	return "", "", nil
}
