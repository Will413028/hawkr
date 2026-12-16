//go:build integration

package measure

type requestHooks struct {
	afterPreRead, afterLock func()
}

func (h requestHooks) preRead() {
	if h.afterPreRead != nil {
		h.afterPreRead()
	}
}

func (h requestHooks) locked() {
	if h.afterLock != nil {
		h.afterLock()
	}
}

func (s *Service) SetRequestHooks(afterPreRead, afterLock func()) {
	s.hooks = requestHooks{afterPreRead: afterPreRead, afterLock: afterLock}
}
