package db

func NullID[I comparable](id I) *I {
	var zero I
	if id == zero {
		return nil
	}
	return &id
}
