package delegation

import "github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"

func DelegationDenialOf(err error) (*DelegationError, bool) { return model.DelegationDenialOf(err) }

type (
	SocialSchedules = socialSchedules
)
