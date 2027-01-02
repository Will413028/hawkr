package app

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

var (
	devSeedStoreA         = ids.MustParse[ids.StoreID]("019a0000-0000-7000-8000-000000001009")
	devSeedStoreB         = ids.MustParse[ids.StoreID]("019a0000-0000-7000-8000-000000001004")
	devSeedSellerAccountA = ids.New[ids.AccountID](func() uuid.UUID { return uuid.MustParse("019a0000-0000-7000-8000-000000000009") })
	devSeedSellerAccountB = ids.New[ids.AccountID](func() uuid.UUID { return uuid.MustParse("019a0000-0000-7000-8000-000000000004") })
	devSeedBuyerAccountA  = ids.New[ids.AccountID](func() uuid.UUID { return uuid.MustParse("019a0000-0000-7000-8000-000000002001") })
	devSeedBuyerAccountB  = ids.New[ids.AccountID](func() uuid.UUID { return uuid.MustParse("019a0000-0000-7000-8000-000000002002") })
	devSeedBothAccount    = ids.New[ids.AccountID](func() uuid.UUID { return uuid.MustParse("019a0000-0000-7000-8000-000000003001") })
)

var devSeedAccountIDs = []ids.AccountID{devSeedSellerAccountB, devSeedSellerAccountA, devSeedBuyerAccountA, devSeedBuyerAccountB, devSeedBothAccount}

func devSeedStores() []seller.DevSeedStore {
	individual := seller.KYCIndividual
	return []seller.DevSeedStore{
		{
			StoreID: devSeedStoreA, StoreCode: 9, AccountID: devSeedSellerAccountA,
			Name:         "日常好物選品",
			Description:  "帆布袋、文具與居家小物，接受客製印刷與大量訂購。",
			ContactPhone: "0912345678",
			Address:      postaladdr.Address{RegionCode: "TW", AdministrativeArea: "67000", Locality: "67000180", PostalCode: "712", Lines: []string{"中山路88號"}},
			ContactName:  "李日常", ContactMobile: "0912345678", SupportEmail: "seller1@hawkr.test",
			LogoKey: "public/seed/store/1009/logo.jpg", LogoAssetID: uuid.MustParse("0192a000-0000-7000-8000-000000001009"),
			KYC: seller.KYCDraftInput{
				SellerType: &individual, ProductType: ptr("生活雜貨"),
			},
		},
		{
			StoreID: devSeedStoreB, StoreCode: 4, AccountID: devSeedSellerAccountB,
			Name:         "晴川辦公用品",
			Description:  "辦公文具、耗材與包材，公司採購可開立統一編號。",
			ContactPhone: "0923456789",
			Address:      postaladdr.Address{RegionCode: "TW", AdministrativeArea: "10016", Locality: "10016010", PostalCode: "880", Lines: []string{"中正路168號"}},
			ContactName:  "陳晴川", ContactMobile: "0923456789", SupportEmail: "seller2@hawkr.test",
			LogoKey: "public/seed/store/1004/logo.jpg", LogoAssetID: uuid.MustParse("0192a000-0000-7000-8000-000000001004"),
			KYC: seller.KYCDraftInput{
				SellerType: &individual, ProductType: ptr("辦公用品"),
			},
		},
	}
}

func ptr[T any](v T) *T { return &v }
