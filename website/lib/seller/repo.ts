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
import { createOwnerPostApi, type OwnerPostClient } from "../posts/owner";
import type { AgreementAcceptanceInput } from "./agreements";

/** 店面的地址：鄉鎮市區代碼（8 碼）與明細；明細可以是空字串。 */
export interface StoreAddress {
	townCode: string;
	addressDetail: string;
}

/**
 * UpdateMyStore 的一次修改：欄位直接取自 proto 的 `Store`，`etag` 是上一次讀到（或上一次寫入回應）的店家
 * 版本，每次寫入都必填。出現的欄位才會列進 update_mask：沒出現就是不動它，`address: null` 是清掉地址。
 */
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

/**
 * 店面寫入的回執。`etag` 是這一次寫入之後的店家版本，同一個畫面的下一次寫入要用它：背景 refetch
 * 回來的版本不能直接抄進表單（會把別人在這段期間的修改當成自己的版本）。代行路徑回的是代行
 * 端點的 version，賣家路徑另外帶回整個 `store`。
 */
export interface StorefrontWriteResult {
	etag?: string;
	store?: Store;
}

/**
 * 店面資料層的介面。賣家路徑讀寫 `SellerAppService`；代行的店面 DTO 不是同一個形狀（12 欄
 * allow-list），代行實作在自己的邊界把 DTO 轉成 `GetMyStoreResponse`，版本放在 `store.etag`。
 */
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

/** StoreUpdate 對應的請求：update_mask 由出現的欄位推導，沒有 etag 的寫入不組出請求。 */
export function buildUpdateMyStoreRequest(
	update: StoreUpdate,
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
		if (address !== null) fields.address = address;
		paths.push("address");
	}
	return create(UpdateMyStoreRequestSchema, {
		store: fields,
		updateMask: fieldMask(StoreSchema, paths),
	});
}

type SellerClient = ReturnType<typeof sellerAppClient>;

export function createSellerStorefrontRepo(
	client: () => SellerClient = sellerAppClient,
): SellerStorefrontRepo {
	const repo: SellerStorefrontRepo = {
		/**
		 * GetMyStore — 純 fetcher。去重與快取交給呼叫端的 TanStack query（`useSellerSelf`，
		 * identity-scoped key）：navbar、seller-center shell、`useCertGate`、各頁同時掛載時
		 * TanStack 自動共用一次請求。Mutation 後由呼叫端 `useInvalidateSellerSelf()` 失效該 query。
		 */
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

/** 賣家路徑的預設實例；下面的具名匯出全部經由它。 */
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

/**
 * ApplyStore 的輸入；地址不設表示沒有填，可以只填鄉鎮市區（明細是空字串）。
 * `acceptedAgreements` 是賣家對 SELLER_TERMS 的同意，版本取自 GetSellerAgreements；帳號已有店家時走更新，不用它。
 */
export interface ApplyStoreInput {
	storeName: string;
	acceptedAgreements: readonly AgreementAcceptanceInput[];
	description?: string;
	contactPhone?: string;
	address?: StoreAddress;
}

/** 申請開店：建立店家並授予賣家角色。已經有店家時回 already_exists。 */
export async function applyStore(input: ApplyStoreInput): Promise<Store> {
	const res = await sellerAppClient().applyStore({
		storeName: input.storeName,
		description: input.description ?? "",
		contactPhone: input.contactPhone ?? "",
		address: input.address
			? {
					townCode: input.address.townCode,
					addressDetail: input.address.addressDetail,
				}
			: undefined,
		acceptedAgreements: input.acceptedAgreements.map((a) => ({
			kind: a.kind,
			version: a.version,
		})),
	});
	if (!res.store) throw new Error("ApplyStore 的回應沒有店家");
	return res.store;
}

/** 帳號此刻能不能申請開店與依序的原因；不要求賣家角色，還沒有店家也可以呼叫。 */
export async function fetchStoreOpening(): Promise<GetMyStoreOpeningResponse> {
	return sellerAppClient().getMyStoreOpening({});
}

/** 關閉店家：帳號與買家身分留著，賣家角色移除。 */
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
			? Number(discount.value.amount)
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
				? Number(discount.value.maxAmount)
				: undefined,
		min_spend: Number(campaign.thresholdAmount),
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
	const discount =
		kind === "percent"
			? {
					case: "percent" as const,
					value: {
						percent: Number(body.value),
						maxAmount: BigInt(Math.trunc(Number(body.maxDiscountAmount ?? 0))),
					},
				}
			: {
					case: "cash" as const,
					value: { amount: BigInt(Math.trunc(Number(body.value))) },
				};
	const response = await couponAppClient().createCampaign({
		campaign: {
			title: body.name,
			discount,
			thresholdAmount: BigInt(Math.trunc(Number(body.min_spend ?? 0))),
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

/**
 * 建立貼文（`SocialAppService.CreatePost`）的輸入 — 可附一張圖片（stagedToken）與一個商品（productId）。
 * 圖片用 uploadImageFile() 回傳的 `stagedToken`（不是 previewUrl），伺服器 finalize 後存成貼文圖片。
 */
export interface CreateSellerPostInput {
	content: string;
	stagedToken?: string;
	productId?: string;
	tags?: string[];
}

/**
 * 修改貼文（`SocialAppService.UpdatePost`）的輸入 — 沒帶 `newStagedToken` 就沿用目前的圖
 * （update_mask 不含圖片）；`keepAssetId` 不進任何請求。
 */
export interface UpdateSellerPostInput {
	content: string;
	keepAssetId?: string;
	newStagedToken?: string;
	/** undefined＝不變；null＝清除商品。 */
	productId?: string | null;
	tags?: string[];
	/** 畫面載入時的貼文版本（`MyPostDetail.etag`）；自助端的樂觀鎖用，代行端取 `meta.expectedVersion`。 */
	etag?: string;
}

/**
 * 賣家對自己的貼文送得出去的兩個目標狀態。
 *
 * **型別上就排除 4401**：`PublishPost` 與 `UnpublishPost` 是兩支各自寫死目標狀態的命令
 * （`SocialAppService`），沒有第三支能把貼文送回未發布。
 * 值域不對稱是契約本身 —— 宣告成 `PostPublishStatusValue` 會讓「改回未發布」在
 * 編譯期看起來合法，然後在執行期變成一個沒有端點可打的分支。
 */
export type PostPublishTarget = Exclude<
	PostPublishStatusValue,
	typeof PostPublishStatus.DRAFT
>;

/**
 * 貼文資料層的介面（56 號 §4.5 L1053）。
 *
 * 與店面同住一支檔案，但**工廠刻意拆兩個**：代行注入時只換得到貼文這一段，
 * CRM／優惠券那半段（§6.1.14 #6／#7 未開放）不會被一起帶進代行工作區。
 */
export interface SellerPostRepo {
	/**
	 * 建立貼文。
	 *
	 * `version` **只有代行路徑會回**：「建立即發布」的第二支呼叫
	 * （`POST .../posts/{postId}/publish`）必填 `expectedVersion`，而新建資源的版本
	 * 只有這一次回應拿得到（缺它是 9260／400）。賣家自助端沒有第二支呼叫，不回。
	 */
	createSellerPost(
		body: CreateSellerPostInput,
		meta?: DelegatedMutationMeta,
	): Promise<{ id?: string; version?: string }>;
	/** 自助端的樂觀鎖版本取自 `body.etag`（畫面載入時的值），寫入前不重讀；版本已變時由呼叫端的錯誤路徑顯示。 */
	updateSellerPost(
		id: number | string,
		body: UpdateSellerPostInput,
		meta?: DelegatedMutationMeta,
	): Promise<void>;
	/**
	 * 發布（4402）／下架（4403）。
	 *
	 * 自助端以第四個參數 `etag`（列表那一列的版本）做樂觀鎖，不在寫入前重讀；
	 * 代行端的版本在 `meta.expectedVersion`，不看 `etag`。
	 *
	 * 目標值域**不含 4401**：兩支端點各自寫死一個目標狀態，沒有第三支能把貼文送回
	 * 未發布。型別上就排除掉，不靠呼叫端自律。
	 */
	setSellerPostPublishStatus(
		id: number | string,
		target: PostPublishTarget,
		meta?: DelegatedMutationMeta,
		etag?: string,
	): Promise<void>;
	deleteSellerPost(id: number | string): Promise<void>;
	/**
	 * 店主讀單篇貼文，不分發布狀態與是否被平台下架（編輯頁與深連結使用；公開詳情
	 * 只回公開的貼文）。查無或不是這家店的貼文丟 `ApiClientError`（`status` 或
	 * `code` 為 404），與其他失敗用同一種方式分辨。
	 */
	fetchSellerPostDetail(id: number | string): Promise<MyPostDetail>;
	fetchSellerPosts(
		sellerId?: number | string,
		params?: { pageSize?: number },
	): Promise<PostListItem[]>;
	/**
	 * 動態數（導覽徽章）：伺服器以資料庫計數的各狀態篇數加總，不含已刪除的貼文；
	 * 不是列表長度（列表一頁有上限）。
	 */
	fetchPostCount(): Promise<number>;
}

/**
 * 店主自己的貼文資料層（SocialAppService 的 owner 方法，Connect）。`clientFor` 可注入是為了測試；
 * client 在每次呼叫時才建立，模組載入時不碰 transport。
 */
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

		/** 店主自己的貼文列表，含草稿與被平台下架的（公開列表讀不到它們）。`sellerId` 保留以相容呼叫點，不使用。 */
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

/** 賣家路徑的預設實例；下面的具名匯出全部經由它。 */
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
