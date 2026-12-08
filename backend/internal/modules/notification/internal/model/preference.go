package model

func Enabled(a Audience, c PrefCategory, ch Channel, overrides map[Channel]bool) bool {
	if !Disableable(a, c, ch) {
		return true
	}
	if v, ok := overrides[ch]; ok {
		return v
	}
	return DefaultEnabled(c, ch)
}
