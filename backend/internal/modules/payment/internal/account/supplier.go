package account

type Supplier struct{ impl Provider }

func SupplierOf(impl Provider) *Supplier { return &Supplier{impl: impl} }

func (s *Supplier) Configured() bool { return s != nil && s.impl != nil }

func ProviderOf(s *Supplier) Provider {
	if !s.Configured() {
		return nil
	}
	return s.impl
}

func (s *Supplier) Name() string { return s.impl.Name() }

func (s *Supplier) Capabilities() Capabilities { return s.impl.Capabilities() }
