package legacymsg

import (
	"errors"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func Of(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if sentence, ok := ae.UserSentence(); ok {
			return sentence.String()
		}
	}
	return err.Error()
}
