package model

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type AddressColumns struct {
	RegionCode, PostalCode, AdministrativeArea, Locality, AddressLine1, AddressLine2 *string
}

func (c AddressColumns) Address() *postaladdr.Address {
	if c.RegionCode == nil {
		return nil
	}
	a := postaladdr.Address{
		RegionCode:         *c.RegionCode,
		PostalCode:         Deref(c.PostalCode),
		AdministrativeArea: Deref(c.AdministrativeArea),
		Locality:           Deref(c.Locality),
	}
	if c.AddressLine1 != nil {
		a.Lines = append(a.Lines, *c.AddressLine1)
	}
	if c.AddressLine2 != nil {
		a.Lines = append(a.Lines, *c.AddressLine2)
	}
	return &a
}

func ColumnsOf(a *postaladdr.Address) AddressColumns {
	if a == nil {
		return AddressColumns{}
	}
	c := AddressColumns{
		RegionCode:         &a.RegionCode,
		PostalCode:         &a.PostalCode,
		AdministrativeArea: &a.AdministrativeArea,
		Locality:           &a.Locality,
	}
	if len(a.Lines) > 0 {
		c.AddressLine1 = &a.Lines[0]
	}
	if len(a.Lines) > 1 {
		c.AddressLine2 = &a.Lines[1]
	}
	return c
}

func SameAddress(a, b *postaladdr.Address) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.RegionCode == b.RegionCode && a.PostalCode == b.PostalCode &&
		a.AdministrativeArea == b.AdministrativeArea && a.Locality == b.Locality &&
		slices.Equal(a.Lines, b.Lines)
}
