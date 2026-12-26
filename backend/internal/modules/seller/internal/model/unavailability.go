package model

import (
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type OpeningUnavailability struct {
	Blocker OpeningBlocker
	Message uitext.Message
}
