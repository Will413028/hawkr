package model

import "slices"

const (
	StoreFieldAddress       = "address"
	StoreFieldContactName   = "contact_name"
	StoreFieldContactMobile = "contact_mobile"
	StoreFieldSupportEmail  = "support_email"
	StoreFieldContactPhone  = "contact_phone"
)

func StoreFieldNames() []string {
	return []string{StoreFieldAddress, StoreFieldContactName, StoreFieldContactMobile, StoreFieldSupportEmail, StoreFieldContactPhone}
}

func MissingStoreFields(p Profile) []string {
	out := []string{}
	if p.Address == nil || len(p.Address.Lines) == 0 {
		out = append(out, StoreFieldAddress)
	}
	if Deref(p.SupportEmail) == "" {
		out = append(out, StoreFieldSupportEmail)
	}
	return out
}

func NewlyMissing(before, after Profile) []string {
	was := MissingStoreFields(before)
	out := []string{}
	for _, f := range MissingStoreFields(after) {
		if !slices.Contains(was, f) {
			out = append(out, f)
		}
	}
	return out
}

func ClearedLockedFields(before, after Profile, status KYCStatus) []string {
	if status != KYCStatusSubmitted && status != KYCStatusApproved {
		return nil
	}
	if cleared := NewlyMissing(before, after); len(cleared) > 0 {
		return cleared
	}
	return nil
}
