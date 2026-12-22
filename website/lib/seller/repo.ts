import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	type Campaign,
	CampaignStatus,
	type DesignatedBuyer,
	TargetType,
	type SellerCampaign as WireSellerCampaign,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import {
	type GetMyStoreOpeningResponse,
	type GetMyStoreResponse,
	type Store,
	StoreSchema,
	type UpdateMyStoreRequest,
	UpdateMyStoreRequestSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import { MoneyError, minorToMoney } from "@hawkr/api/proto/money";
import { type TwAddressParts, twPostalAddress } from "../addresses/postal";
import { type ApiEnvelope, authedFetch } from "../api/client";
import type { DelegatedMutationMeta } from "../api/delegated";
import type { MyPostDetail, PostListItem } from "../api/openapi-types";
import {
	PostPublishStatus,
	type PostPublishStatusValue,
} from "../codemeta/enums";
import { couponAppClient } from "../connect/coupon";
import { sellerAppClient } from "../connect/seller";
import { socialAppClient } from "../connect/social";
import {
	formatTaipeiIsoDate,
	taipeiDayEndUtc,
	taipeiDayStartUtc,
} from "../date/taipei";
import { minorNumber } from "../money/minor-units";
import { createOwnerPostApi, type OwnerPostClient } from "../posts/owner";
import type { AgreementAcceptanceInput } from "./agreements";

export type StoreAddress = TwAddressParts;

export type StoreUpdate = Pick<
	MessageInitShape<typeof StoreSchema>,
	| "storeName"
	| "description"
	| "contactPhone"
	| "contactName"
	| "contactMobile"
	| "supportEmail"
	| "prize"
	| "websiteUrl"
	| "logoStagedToken"
	| "coverStagedToken"
> & {
	etag: string;
	address?: StoreAddress | null;
};

export interface StorefrontWriteResult {
	etag?: string;
	store?: Store;
}

export interface SellerStorefrontRepo {
	fetchMyStore(): Promise<GetMyStoreResponse>;
	updateMyStore(
		update: StoreUpdate,
		meta?: DelegatedMutationMeta,
	): Promise<StorefrontWriteResult>;
	updateStoreLogo(
		etag: string,
		stagedToken: string,
		meta?: DelegatedMutationMeta,
	): Promise<StorefrontWriteResult>;
	updateStoreCover(
		etag: string,
		stagedToken: string,
		meta?: DelegatedMutationMeta,
	): Promise<StorefrontWriteResult>;
}

export function buildUpdateMyStoreRequest(
	update: StoreUpdate,
	requestId: string = crypto.randomUUID(),
): UpdateMyStoreRequest {
	const { etag, address, ...changes } = update;
	if (!etag) {
		throw new Error("UpdateMyStore 需要店家的 etag");
	}
	const fields: MessageInitShape<typeof StoreSchema> = { etag };
	const paths: string[] = [];
	for (const key of Object.keys(changes) as (keyof typeof changes)[]) {
		const value = changes[key];
		if (value === undefined) continue;
		Object.assign(fields, { [key]: value });
		paths.push(StoreSchema.field[key].name);
	}
	if (address !== undefined) {
		if (address !== null) fields.address = twPostalAddress(address);
		paths.push("address");
	}
	return create(UpdateMyStoreRequestSchema, {
		store: fields,
		updateMask: fieldMask(StoreSchema, paths),
		requestId,
	});
}

type SellerClient = ReturnType<typeof sellerAppClient>;

export function createSellerStorefrontRepo(
	client: () => SellerClient = sellerAppClient,
): SellerStorefrontRepo {
	const repo: SellerStorefrontRepo = {
		fetchMyStore: () => client().getMyStore({}),

		async updateMyStore(update) {
			const res = await client().updateMyStore(
				buildUpdateMyStoreRequest(update),
			);
			return { etag: res.store?.etag, store: res.store };
		},

		updateStoreLogo: (etag, stagedToken) =>
			repo.updateMyStore({ etag, logoStagedToken: stagedToken }),

		updateStoreCover: (etag, stagedToken) =>
			repo.updateMyStore({ etag, coverStagedToken: stagedToken }),
	};
	return repo;
}

export const sellerStorefrontRepo = createSellerStorefrontRepo();

export const fetchMyStore: SellerStorefrontRepo["fetchMyStore"] = () =>
	sellerStorefrontRepo.fetchMyStore();

export const updateMyStore: SellerStorefrontRepo["updateMyStore"] = (
	update,
	meta,
) => sellerStorefrontRepo.updateMyStore(update, meta);

export async function completeOnboarding(etag: string): Promise<Store> {
	const res = await sellerAppClient().completeMyStoreOnboarding({ etag });
	if (!res.store) throw new Error("CompleteMyStoreOnboarding 的回應沒有店家");
	return res.store;
}

export interface ApplyStoreInput {
	storeName: string;
	acceptedAgreements: readonly AgreementAcceptanceInput[];
	description?: string;
	contactPhone?: string;
	address?: StoreAddress;
}

export async function applyStore(input: ApplyStoreInput): Promise<Store> {
	const res = await sellerAppClient().applyStore({
		storeName: input.storeName,
		description: input.description ?? "",
		contactPhone: input.contactPhone ?? "",
		address: input.address ? twPostalAddress(input.address) : undefined,
		acceptedAgreements: input.acceptedAgreements.map((a) => ({
			kind: a.kind,
			version: a.version,
		})),
	});
	if (!res.store) throw new Error("ApplyStore 的回應沒有店家");
	return res.store;
}

export async function fetchStoreOpening(): Promise<GetMyStoreOpeningResponse> {
	return sellerAppClient().getMyStoreOpening({});
}

export async function closeMyStore(): Promise<Store> {
	const res = await sellerAppClient().closeMyStore({});
	if (!res.store) throw new Error("CloseMyStore 的回應沒有店家");
	return res.store;
}

export type SellerCouponKind = "amount" | "percent";

export type SellerCouponTarget = "all" | "members" | "specific";

export interface SellerCoupon {
	id: string;
	name: string;
	type: SellerCouponKind;
	value: number;
	maxDiscountAmount?: number;
	min_spend?: number;
	starts_at?: number;
	expires_at?: number;
	usage_limit?: number;
	usage_count?: number;
	status?: string;
	targetType?: SellerCouponTarget | string;
	buyerAccountIds?: string[];
	targetAccounts?: {
		buyerId?: string;
		nickname?: string;
	}[];
}

function targetTypeFor(
	value: SellerCouponTarget | string | undefined,
): TargetType {
	switch (value) {
		case "members":
			return TargetType.MEMBER;
		case "specific":
			return TargetType.DESIGNATED;
		default:
			return TargetType.ALL;
	}
}

function campaignTarget(value: TargetType): SellerCouponTarget {
	switch (value) {
		case TargetType.MEMBER:
			return "members";
		case TargetType.DESIGNATED:
			return "specific";
		default:
			return "all";
	}
}

function campaignTimestamp(value?: Campaign["startTime"]): number | undefined {
	return value ? Math.floor(timestampDate(value).getTime() / 1000) : undefined;
}

function campaignStatus(value: CampaignStatus): string {
	switch (value) {
		case CampaignStatus.ENDED:
			return "ended";
		case CampaignStatus.DRAFT:
			return "draft";
		default:
			return "active";
	}
}

function mapSellerCampaign(
	value: WireSellerCampaign,
	buyers: DesignatedBuyer[] = [],
): SellerCoupon | undefined {
	const campaign = value.campaign;
	if (!campaign) return undefined;
	const discount = campaign.discount;
	const isPercent = discount.case === "percent";
	const amount =
		discount.case === "cash"
			? minorNumber(discount.value.amount)
			: discount.case === "percent"
				? discount.value.percent
				: 0;
	return {
		id: campaign.id,
		name: campaign.title,
		type: isPercent ? "percent" : "amount",
		value: amount,
		maxDiscountAmount:
			discount.case === "percent"
				? minorNumber(discount.value.maxAmount)
				: undefined,
		min_spend: minorNumber(campaign.thresholdAmount),
		starts_at: campaignTimestamp(campaign.startTime),
		expires_at: campaignTimestamp(campaign.endTime),
		usage_limit: value.totalIssueLimit,
		usage_count: value.issuedCount,
		status: campaignStatus(value.status),
		targetType: campaignTarget(campaign.targetType),
		buyerAccountIds: buyers.map((buyer) => buyer.buyerId),
		targetAccounts: buyers.map((buyer) => ({
			buyerId: buyer.buyerId,
			nickname: buyer.name,
		})),
	};
}

function pageSizeOf(value: number | undefined, fallback: number): number {
	return Math.max(1, Math.min(100, Math.trunc(value ?? fallback)));
}

export async function fetchSellerCoupons({
	pageSize = 20,
}: {
	pageSize?: number;
} = {}): Promise<SellerCoupon[]> {
	const response = await couponAppClient().listCampaigns({
		pageSize: pageSizeOf(pageSize, 20),
	});
	return response.campaigns.flatMap((campaign) => {
		const mapped = mapSellerCampaign(campaign);
		return mapped ? [mapped] : [];
	});
}

export async function fetchSellerCoupon(
	id: string,
): Promise<SellerCoupon | null> {
	try {
		const response = await couponAppClient().getCampaign({ campaignId: id });
		return response.campaign
			? (mapSellerCampaign(response.campaign, response.designatedBuyers) ??
					null)
			: null;
	} catch (error) {
		if (ConnectError.from(error).code === Code.NotFound) return null;
		throw error;
	}
}

export type CreateSellerCouponInput = Omit<
	SellerCoupon,
	"id" | "usage_count"
> & { starts_at: number; expires_at: number };

function campaignDate(seconds: number, endOfDay = false) {
	const day = formatTaipeiIsoDate(seconds);
	const boundary = endOfDay ? taipeiDayEndUtc(day) : taipeiDayStartUtc(day);
	return timestampFromDate(new Date(boundary));
}

export async function createSellerCoupon(
	body: CreateSellerCouponInput,
): Promise<{ id?: string }> {
	const kind = body.type === "percent" ? "percent" : "amount";
	const targetType = targetTypeFor(body.targetType);
	const store = await sellerStorefrontRepo.fetchMyStore();
	const currency = store.store?.currencyCode;
	if (!currency) throw new MoneyError("store currency is missing");
	const discount =
		kind === "percent"
			? {
					case: "percent" as const,
					value: {
						percent: Number(body.value),
						maxAmount: minorToMoney(
							currency,
							BigInt(Math.trunc(Number(body.maxDiscountAmount ?? 0))),
						),
					},
				}
			: {
					case: "cash" as const,
					value: {
						amount: minorToMoney(
							currency,
							BigInt(Math.trunc(Number(body.value))),
						),
					},
				};
	const response = await couponAppClient().createCampaign({
		campaign: {
			title: body.name,
			discount,
			thresholdAmount: minorToMoney(
				currency,
				BigInt(Math.trunc(Number(body.min_spend ?? 0))),
			),
			targetType,
			startTime: campaignDate(body.starts_at),
			endTime: campaignDate(body.expires_at, true),
			totalIssueLimit: body.usage_limit,
			designatedBuyerIds:
				targetType === TargetType.DESIGNATED
					? (body.buyerAccountIds ?? [])
					: [],
		},
	});
	return { id: response.campaign?.campaign?.id };
}

export async function deleteSellerCoupon(id: string): Promise<void> {
	await couponAppClient().endCampaign({ campaignId: id });
}

export interface CreateSellerPostInput {
	content: string;
	stagedToken?: string;
	productId?: string;
	tags?: string[];
}

export interface UpdateSellerPostInput {
	content: string;
	keepAssetId?: string;
	newStagedToken?: string;

	productId?: string | null;
	tags?: string[];

	etag?: string;
}

export type PostPublishTarget = Exclude<
	PostPublishStatusValue,
	typeof PostPublishStatus.DRAFT
>;

export interface SellerPostRepo {
	createSellerPost(
		body: CreateSellerPostInput,
		meta?: DelegatedMutationMeta,
	): Promise<{ id?: string; version?: string }>;

	updateSellerPost(
		id: number | string,
		body: UpdateSellerPostInput,
		meta?: DelegatedMutationMeta,
	): Promise<void>;

	setSellerPostPublishStatus(
		id: number | string,
		target: PostPublishTarget,
		meta?: DelegatedMutationMeta,
		etag?: string,
	): Promise<void>;
	deleteSellerPost(id: number | string): Promise<void>;

	fetchSellerPostDetail(id: number | string): Promise<MyPostDetail>;
	fetchSellerPosts(
		sellerId?: number | string,
		params?: { pageSize?: number },
	): Promise<PostListItem[]>;

	fetchPostCount(): Promise<number>;
}

export function createSellerPostRepo(
	clientFor: () => OwnerPostClient = socialAppClient,
): SellerPostRepo {
	const api = () => createOwnerPostApi(clientFor());
	return {
		async createSellerPost(body: CreateSellerPostInput) {
			return api().create(body);
		},

		async updateSellerPost(id: number | string, body: UpdateSellerPostInput) {
			const { etag, ...fields } = body;
			await api().update(String(id), fields, etag);
		},

		async setSellerPostPublishStatus(
			id: number | string,
			target: PostPublishTarget,
			_meta?: DelegatedMutationMeta,
			etag?: string,
		) {
			await api().setPublished(
				String(id),
				target === PostPublishStatus.PUBLISHED,
				etag,
			);
		},

		async deleteSellerPost(id: number | string) {
			await api().remove(String(id));
		},

		async fetchSellerPostDetail(id: number | string): Promise<MyPostDetail> {
			return api().detail(String(id));
		},

		async fetchSellerPosts(
			_sellerId?: number | string,
			params?: { pageSize?: number },
		): Promise<PostListItem[]> {
			return api().list(params?.pageSize ?? 50);
		},

		async fetchPostCount(): Promise<number> {
			return api().count();
		},
	};
}

export const sellerPostRepo = createSellerPostRepo();

export const createSellerPost: SellerPostRepo["createSellerPost"] = (
	body,
	meta,
) => sellerPostRepo.createSellerPost(body, meta);

export const updateSellerPost: SellerPostRepo["updateSellerPost"] = (
	id,
	body,
	meta,
) => sellerPostRepo.updateSellerPost(id, body, meta);

export const setSellerPostPublishStatus: SellerPostRepo["setSellerPostPublishStatus"] =
	(id, target, meta, etag) =>
		sellerPostRepo.setSellerPostPublishStatus(id, target, meta, etag);

export const deleteSellerPost: SellerPostRepo["deleteSellerPost"] = (id) =>
	sellerPostRepo.deleteSellerPost(id);

export const fetchSellerPosts: SellerPostRepo["fetchSellerPosts"] = (
	sellerId,
	params,
) => sellerPostRepo.fetchSellerPosts(sellerId, params);
