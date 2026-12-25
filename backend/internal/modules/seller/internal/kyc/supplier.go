package kyc

type Supplier struct{ impl Registry }

func SupplierOf(impl Registry) *Supplier { return &Supplier{impl: impl} }

func (s *Supplier) Configured() bool { return s != nil && s.impl != nil }

func RegistryOf(s *Supplier) Registry {
	if !s.Configured() {
		return nil
	}
	return s.impl
}
