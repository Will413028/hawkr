package evidence

import (
	"fmt"
	"uuid"
)

type Module interface {
	EvidenceModule() string
}

type ImageUnavailableError[M Module] struct {
	ContentID uuid.UUID
}

func (e *ImageUnavailableError[M]) Error() string {
	var m M
	return fmt.Sprintf("%s: evidence image unavailable for content %s", m.EvidenceModule(), e.ContentID)
}
