package model

import (
	"reflect"
	"slices"
)

const (
	StoreFieldAddress       = "address"
	StoreFieldContactName   = "contact_name"
	StoreFieldContactMobile = "contact_mobile"
	StoreFieldSupportEmail  = "support_email"
	StoreFieldContactPhone  = "contact_phone"
	StoreFieldStoreName     = "store_name"
	StoreFieldDescription   = "description"
	StoreFieldPrize         = "prize"
	StoreFieldWebsiteURL    = "website_url"
	StoreFieldLogo          = "logo"
	StoreFieldCover         = "cover"
)

func ChangedProfileFields(before, after Profile) []string {
	out := []string{}
	for _, f := range []struct {
		name string
		same bool
	}{
		{StoreFieldStoreName, before.StoreName == after.StoreName},
		{StoreFieldDescription, Deref(before.Description) == Deref(after.Description)},
		{StoreFieldContactPhone, Deref(before.ContactPhone) == Deref(after.ContactPhone)},
		{StoreFieldContactName, Deref(before.ContactName) == Deref(after.ContactName)},
		{StoreFieldContactMobile, Deref(before.ContactMobile) == Deref(after.ContactMobile)},
		{StoreFieldSupportEmail, Deref(before.SupportEmail) == Deref(after.SupportEmail)},
		{StoreFieldAddress, reflect.DeepEqual(before.Address, after.Address)},
		{StoreFieldPrize, Deref(before.Prize) == Deref(after.Prize)},
		{StoreFieldWebsiteURL, Deref(before.WebsiteURL) == Deref(after.WebsiteURL)},
	} {
		if !f.same {
			out = append(out, f.name)
		}
	}
	return out
}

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
