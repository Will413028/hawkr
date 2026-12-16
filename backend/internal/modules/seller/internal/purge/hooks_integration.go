//go:build integration

package purge

type hooks struct {
	candidates      func()
	purgeCandidates func()
	beforePurge     func()
}

func (h hooks) afterCandidates() {
	if h.candidates != nil {
		h.candidates()
	}
}

func (h hooks) afterPurgeCandidates() {
	if h.purgeCandidates != nil {
		h.purgeCandidates()
	}
}

func (s *Service) SetAfterCandidates(fn func()) { s.hooks.candidates = fn }

func (s *Service) SetAfterPurgeCandidates(fn func()) { s.hooks.purgeCandidates = fn }

func (h hooks) beforePurgeBatch() {
	if h.beforePurge != nil {
		h.beforePurge()
	}
}

func (s *Service) SetBeforePurgeBatch(fn func()) { s.hooks.beforePurge = fn }
