package storage

type Supplier struct{ store Store }

func Wrap(s Store) *Supplier { return &Supplier{store: s} }

func (s *Supplier) Configured() bool { return s != nil && s.store != nil }

func Of(s *Supplier) Store {
	if !s.Configured() {
		return nil
	}
	return s.store
}
