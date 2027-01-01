import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { CouponAdminService } from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { Role } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { FakeBff } from "./fake-bff";

export const SHARED_EMAIL = "ming@example.com";

export const accounts = [
	{
		id: "019b4a52-7c1e-7d3a-9f20-000000000a01",
		buyerId: "019b4a52-7c1e-7d3a-9f20-000000000b01",
		email: SHARED_EMAIL,
		roles: [Role.SELLER],
		createTime: timestampFromDate(new Date("2026-03-01T02:00:00Z")),
	},
	{
		id: "019b4a52-7c1e-7d3a-9f20-000000000a02",
		buyerId: "019b4a52-7c1e-7d3a-9f20-000000000b02",
		email: SHARED_EMAIL,
		roles: [Role.SELLER],
		createTime: timestampFromDate(new Date("2026-08-15T02:00:00Z")),
	},
];

export const stores = [
	{
		id: "019b4a52-7c1e-7d3a-9f20-000000000c01",
		accountId: accounts[0].id,
		storeName: "阿明茶行",
		storeCode: "MING01",
		status: StoreStatus.ACTIVE,
	},
	{
		id: "019b4a52-7c1e-7d3a-9f20-000000000c02",
		accountId: accounts[1].id,
		storeName: "阿明茶行二店",
		storeCode: "MING02",
		status: StoreStatus.ACTIVE,
	},
];

export const ADMIN_EMAIL = "lin@hawkr.example";

export const admins = [
	{ id: "019b4a52-7c1e-7d3a-9f20-000000000d01", email: ADMIN_EMAIL },
	{ id: "019b4a52-7c1e-7d3a-9f20-000000000d02", email: ADMIN_EMAIL },
];

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

function requireIds(ids: readonly string[]) {
	if (ids.some((id) => !UUID.test(id)))
		throw new ConnectError("invalid id", Code.InvalidArgument);
}

export function serveDirectory(bff: FakeBff) {
	bff.on(IdentityAdminService.method.getSession, () => ({
		admin: admins[0],
		availableCurrencyCodes: ["TWD"],
	}));
	bff.on(IdentityAdminService.method.listAdmins, () => ({ admins }));
	bff.on(IdentityAdminService.method.listAccounts, (request) => ({
		accounts: accounts.filter((account) => account.email === request.email),
	}));
	bff.on(IdentityAdminService.method.getAccount, (request) => ({
		account: accounts.find((account) => account.id === request.accountId),
	}));
	bff.on(IdentityAdminService.method.batchGetAdmins, (request) => {
		requireIds(request.ids);
		return {
			admins: admins.filter((admin) => request.ids.includes(admin.id)),
		};
	});
	bff.on(IdentityAdminService.method.batchGetAccountReferences, (request) => {
		requireIds([...request.accountIds, ...request.buyerIds]);
		return {
			references: accounts
				.filter(
					(account) =>
						request.accountIds.includes(account.id) ||
						request.buyerIds.includes(account.buyerId),
				)
				.map((account) => ({
					accountId: account.id,
					buyerId: account.buyerId,
					maskedEmail: "m***@example.com",
				})),
		};
	});
	bff.on(SellerAdminService.method.listStores, (request) => ({
		stores:
			request.status === StoreStatus.CLOSED
				? []
				: stores
						.filter((store) => store.accountId === request.accountId)
						.map((store) => ({ store })),
	}));
	bff.on(SellerAdminService.method.batchGetStores, (request) => {
		requireIds(request.ids);
		return {
			stores: stores.filter((store) => request.ids.includes(store.id)),
		};
	});
	bff.on(DelegationAdminService.method.listSessions, () => ({}));
	bff.on(CouponAdminService.method.listCampaigns, () => ({}));
	bff.on(CouponAdminService.method.listBuyerVouchers, () => ({}));
}
