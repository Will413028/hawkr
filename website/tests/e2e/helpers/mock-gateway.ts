import type { Page, Route } from "@playwright/test";
import { ACTIVE_ROLE_STORAGE_KEY } from "../../../lib/auth/active-role";
import { signInWithSessionCookie } from "./session-cookie";

const API = "**/api/v1";

export async function seedStoredActiveRole(
	page: Page,
	role: "buyer" | "seller",
): Promise<void> {
	await page.addInitScript(
		([key, value]) => {
			try {
				const seededKey = `${key}:e2e-seeded`;
				if (sessionStorage.getItem(seededKey) === "1") return;
				localStorage.setItem(key, value);
				sessionStorage.setItem(seededKey, "1");
			} catch {}
		},
		[ACTIVE_ROLE_STORAGE_KEY, role] as const,
	);
}

export interface MockIdentity {
	accountId: string;

	roles: ReadonlyArray<"buyer" | "seller">;
	suspended?: boolean;
	restricted?: boolean;
}

function identityMethod(service: string, method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.identity\\.v1alpha1\\.${service}/${method}(?:\\?|$)`,
	);
}
export const GET_SESSION_URL = identityMethod(
	"IdentityAppService",
	"GetSession",
);

export const GET_CONTACT_EMAIL_URL = identityMethod(
	"IdentityAppService",
	"GetContactEmail",
);

export const LIST_LINKED_IDENTITIES_URL = identityMethod(
	"IdentityAppService",
	"ListLinkedIdentities",
);

export function isGetSessionUrl(url: string): boolean {
	return GET_SESSION_URL.test(url);
}

function sellerMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.seller\\.v1alpha1\\.SellerAppService/${method}(?:\\?|$)`,
	);
}
export const GET_MY_STORE_URL = sellerMethod("GetMyStore");

export function couponMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.coupon\\.v1alpha1\\.CouponAppService/${method}(?:\\?|$)`,
	);
}

export function couponPublicMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.coupon\\.v1alpha1\\.CouponPublicService/${method}(?:\\?|$)`,
	);
}

export function catalogPublicMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.catalog\\.v1alpha1\\.CatalogPublicService/${method}(?:\\?|$)`,
	);
}

export function sellerCatalogMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.catalog\\.v1alpha1\\.SellerCatalogAppService/${method}(?:\\?|$)`,
	);
}

export function socialMethod(
	service: "SocialPublicService" | "SocialAppService",
	method: string,
): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.social\\.v1alpha1\\.${service}/${method}(?:\\?|$)`,
	);
}

export function connectRequestMessage(route: Route): Record<string, unknown> {
	const request = route.request();
	if (request.method() === "GET") {
		const raw = new URL(request.url()).searchParams.get("message");
		return raw ? (JSON.parse(raw) as Record<string, unknown>) : {};
	}
	return (request.postDataJSON() as Record<string, unknown> | null) ?? {};
}

export function paymentMethod(method: "CreatePayment" | "GetPayment"): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.payment\\.v1alpha1\\.PaymentAppService/${method}(?:\\?|$)`,
	);
}
export const GET_MY_KYC_URL = sellerMethod("GetMyKYC");
export const GET_MY_PAYMENT_ACCOUNT_URL = sellerMethod("GetMyPaymentAccount");
export const LIST_MY_SHIPPING_PROFILES_URL = sellerMethod(
	"ListMyShippingProfiles",
);
export const LIST_MY_SHIPPING_OPTIONS_URL = sellerMethod(
	"ListMyShippingOptions",
);
export const GET_MY_SHIPPING_PROFILE_URL = sellerMethod("GetMyShippingProfile");
export const CREATE_MY_SHIPPING_PROFILE_URL = sellerMethod(
	"CreateMyShippingProfile",
);
export const UPDATE_MY_SHIPPING_PROFILE_URL = sellerMethod(
	"UpdateMyShippingProfile",
);
export const LIST_SHIPPING_ZONE_TEMPLATES_URL = sellerMethod(
	"ListShippingZoneTemplates",
);
export const GET_MY_ONBOARDING_URL = sellerMethod("GetMyOnboarding");
export const REFRESH_MY_PAYMENT_ACCOUNT_URL = sellerMethod(
	"RefreshMyPaymentAccount",
);
export const UPDATE_MY_STORE_URL = sellerMethod("UpdateMyStore");
export const GET_MY_DASHBOARD_URL = sellerMethod("GetMyDashboard");
export const LIST_MY_MEASURES_URL = sellerMethod("ListMyMeasures");
export const LIST_MY_INQUIRIES_URL = sellerMethod("ListMyInquiries");
export const LIST_MY_REPORTS_URL =
	/\/api\/connect\/hawkr\.moderation\.v1alpha1\.ModerationAppService\/ListMyReports(?:\?|$)/;
function moderationMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.moderation\\.v1alpha1\\.ModerationAppService/${method}(?:\\?|$)`,
	);
}
export const GET_MY_REPORT_URL = moderationMethod("GetMyReport");
export const LIST_MY_ENFORCEMENTS_URL = moderationMethod("ListMyEnforcements");
export const GET_MY_ENFORCEMENT_URL = moderationMethod("GetMyEnforcement");
export const SUBMIT_ENFORCEMENT_APPEAL_URL = moderationMethod(
	"SubmitEnforcementAppeal",
);
export const LIST_BLOCKED_BUYERS_URL = sellerMethod("ListBlockedBuyers");
export const GET_MY_STORE_OPENING_URL = sellerMethod("GetMyStoreOpening");
export const GET_MY_PAYOUT_STORES_URL = sellerMethod("GetMyPayoutStores");

export const ALL_SELLER_CAPABILITIES = [
	"ACCOUNT_SELF_READ",
	"STOREFRONT_WRITE",
	"PRODUCT_MANAGE",
	"ORDER_FULFILL",
	"ORDER_CONTRACT",
	"MARKETING",
	"CONTENT_CONTRACT",
	"CHAT_SEND",
	"CHAT_READ",
	"NOTIFICATION",
	"ACCOUNT_CLOSE",
] as const;
export type MockSellerCapability = (typeof ALL_SELLER_CAPABILITIES)[number];

export const SUSPENDED_SELLER_CAPABILITIES: readonly MockSellerCapability[] = [
	"ACCOUNT_SELF_READ",
	"ORDER_FULFILL",
	"ORDER_CONTRACT",
	"CHAT_SEND",
	"CHAT_READ",
	"NOTIFICATION",
	"CONTENT_CONTRACT",
	"ACCOUNT_CLOSE",
];

export const CLOSING_SELLER_CAPABILITIES: readonly MockSellerCapability[] = [
	"ACCOUNT_SELF_READ",
	"ORDER_FULFILL",
	"ORDER_CONTRACT",
	"CONTENT_CONTRACT",
	"CHAT_SEND",
	"CHAT_READ",
	"NOTIFICATION",
];

export type MockSellerRequirement =
	| "STORE_ACTIVE"
	| "NOT_SUSPENDED"
	| "ONBOARDING_COMPLETE"
	| "STORE_NAME"
	| "LOGO"
	| "ADDRESS"
	| "NOT_CLOSING";

const SELLER_REQUIREMENT_ORDER: readonly MockSellerRequirement[] = [
	"STORE_ACTIVE",
	"NOT_SUSPENDED",
	"ONBOARDING_COMPLETE",
	"STORE_NAME",
	"LOGO",
	"ADDRESS",
	"NOT_CLOSING",
];

function inRequirementOrder(
	requirements: readonly MockSellerRequirement[],
): MockSellerRequirement[] {
	return [...requirements].sort(
		(a, b) =>
			SELLER_REQUIREMENT_ORDER.indexOf(a) - SELLER_REQUIREMENT_ORDER.indexOf(b),
	);
}

export interface MockStore {
	id: string;
	currencyCode?: string;
	storeCode?: string;
	storeName?: string;
	description?: string;
	contactPhone?: string;
	contactName?: string;
	contactMobile?: string;
	supportEmail?: string;
	address?: {
		regionCode: string;
		administrativeArea: string;
		locality: string;
		addressLines: string[];
	};
	prize?: string;
	websiteUrl?: string;

	onboardingCompleted?: boolean;
	status?: "ACTIVE" | "CLOSING";

	etag?: string;
	logoUriTemplate?: string;

	suspended?: boolean;

	capabilities?: readonly MockSellerCapability[];

	missingRequirements?: readonly MockSellerRequirement[];
}

function missingOfInactive(store: MockStore): MockSellerRequirement[] {
	const missing: MockSellerRequirement[] = [];
	if (store.suspended) missing.push("NOT_SUSPENDED");
	if (store.status === "CLOSING") missing.push("NOT_CLOSING");
	return inRequirementOrder(missing.length > 0 ? missing : ["NOT_SUSPENDED"]);
}

export function myStoreJson(store: MockStore) {
	const missing = inRequirementOrder(store.missingRequirements ?? []);
	const granted = new Set(store.capabilities ?? ALL_SELLER_CAPABILITIES);
	return {
		store: {
			id: store.id,
			...(store.storeCode ? { storeCode: store.storeCode } : {}),
			storeName: store.storeName ?? "",
			description: store.description ?? "",
			contactPhone: store.contactPhone ?? "",
			contactName: store.contactName ?? "",
			contactMobile: store.contactMobile ?? "",
			supportEmail: store.supportEmail ?? "",
			...(store.address ? { address: store.address } : {}),
			prize: store.prize ?? "",
			websiteUrl: store.websiteUrl ?? "",
			onboardingCompleted: store.onboardingCompleted ?? true,
			currencyCode: store.currencyCode ?? "TWD",
			...(store.logoUriTemplate
				? { logo: { uriTemplate: store.logoUriTemplate } }
				: {}),
			status: `STORE_STATUS_${store.status ?? "ACTIVE"}`,
			etag: store.etag ?? "e1",
		},
		...(store.suspended ? { suspended: true } : {}),
		capabilities: [
			...ALL_SELLER_CAPABILITIES.map((c) => ({
				capability: `SELLER_CAPABILITY_${c}`,
				active: granted.has(c),
				missing: granted.has(c)
					? []
					: missingOfInactive(store).map((r) => `SELLER_REQUIREMENT_${r}`),
			})),
			{
				capability: "SELLER_CAPABILITY_PUBLIC_LISTING",
				active: missing.length === 0,
				missing: missing.map((r) => `SELLER_REQUIREMENT_${r}`),
			},
		],
	};
}

export interface MockMeasureFinding {
	id: string;

	category: "FOOD_SAFETY" | "FAKE_CERTIFICATION" | "FRAUD" | "MISLEADING_INFO";
	severity: "LOW" | "MEDIUM" | "HIGH" | "CRITICAL";
	createTime: string;
}

export interface MockMeasureRequest {
	id: string;

	kind: "APPEAL" | "REMEDIATION";
	state: "PENDING" | "ACCEPTED" | "REJECTED" | "CLOSED";
	reason: string;
	submitTime: string;
	decisionReason?: string;
	decideTime?: string;

	closeCause?: "REVOKED" | "ENDED";
}

function measureRequestJson(request: MockMeasureRequest) {
	return {
		id: request.id,
		kind: `MEASURE_REQUEST_KIND_${request.kind}`,
		state: `MEASURE_REQUEST_STATE_${request.state}`,
		reason: request.reason,
		submitTime: request.submitTime,
		...(request.decisionReason
			? { decisionReason: request.decisionReason }
			: {}),
		...(request.decideTime ? { decideTime: request.decideTime } : {}),
		...(request.closeCause
			? { closeCause: `MEASURE_REQUEST_CLOSE_CAUSE_${request.closeCause}` }
			: {}),
	};
}

export interface MockMeasure {
	id: string;
	kind: "WARNING" | "SUSPENSION" | "TERMINATION";
	basis: "VIOLATION" | "RISK" | "CONTRACT";
	findings?: readonly MockMeasureFinding[];
	riskGround?:
		| "TRANSACTION"
		| "FOOD_SAFETY"
		| "FRAUD"
		| "PERSONAL_DATA"
		| "INFRINGEMENT"
		| "SECURITY"
		| "FULFILLMENT"
		| "EXTERNAL_ORDER";
	statement: string;
	state: "ISSUED" | "SCHEDULED" | "ACTIVE" | "ENDED" | "REVOKED";

	period?: { startTime: string; endTime?: string };

	requests?: readonly MockMeasureRequest[];
	createTime: string;

	etag?: string;
	canAppeal: boolean;

	canRequestRemediation?: boolean;

	remediationUnavailabilities?: readonly MockUnavailability<
		| "REMEDIATION_PENDING"
		| "APPEAL_PENDING"
		| "COOLDOWN"
		| "NOT_RISK"
		| "NOT_ACTIVE"
	>[];

	nextRemediationTime?: string;

	rejectionCooldownSeconds?: number;
	revokeReason?: "APPEAL_ACCEPTED" | "CASCADED";

	terminationGround?:
		| "NOTICE"
		| "MATERIAL_BREACH"
		| "CEASED_BUSINESS"
		| "DISSOLUTION"
		| "BANKRUPTCY"
		| "LICENSE_REVOKED"
		| "FOOD_SAFETY_INCIDENT"
		| "FRAUD"
		| "PLATFORM_SECURITY"
		| "OTHER_SERIOUS"
		| "LINKED_ACCOUNT";

	appealDeadlineTime?: string;

	appealUnavailabilities?: readonly MockUnavailability<
		"REVOKED" | "ALREADY_APPEALED" | "APPEAL_WINDOW_ENDED" | "REQUEST_PENDING"
	>[];
}

export interface MockUnavailability<R extends string> {
	reason: R;
	message?: string;
}

function unavailabilityJson<R extends string>(
	prefix: string,
	u: MockUnavailability<R>,
) {
	return {
		reason: `${prefix}${u.reason}`,
		...(u.message === undefined
			? {}
			: { message: { locale: "zh-TW", message: u.message } }),
	};
}

export function measureJson(measure: MockMeasure) {
	return {
		id: measure.id,
		kind: `MEASURE_KIND_${measure.kind}`,
		basis: `MEASURE_BASIS_${measure.basis}`,
		...(measure.findings && measure.findings.length > 0
			? {
					findings: measure.findings.map((finding) => ({
						id: finding.id,
						category: `POLICY_CATEGORY_${finding.category}`,
						severity: `VIOLATION_SEVERITY_${finding.severity}`,
						createTime: finding.createTime,
					})),
				}
			: {}),
		...(measure.riskGround
			? { riskGround: `RISK_GROUND_${measure.riskGround}` }
			: {}),
		...(measure.statement ? { statement: measure.statement } : {}),
		state: `MEASURE_STATE_${measure.state}`,
		...(measure.period ? { period: measure.period } : {}),
		createTime: measure.createTime,
		etag: measure.etag ?? "m1",
		...(measure.canAppeal ? { canAppeal: true } : {}),
		...(measure.revokeReason
			? { revokeReason: `REVOKE_REASON_${measure.revokeReason}` }
			: {}),
		...(measure.requests && measure.requests.length > 0
			? { requests: measure.requests.map(measureRequestJson) }
			: {}),
		...(measure.remediationUnavailabilities &&
		measure.remediationUnavailabilities.length > 0
			? {
					remediationUnavailabilities: measure.remediationUnavailabilities.map(
						(u) => unavailabilityJson("REMEDIATION_UNAVAILABLE_REASON_", u),
					),
				}
			: {}),
		...(measure.canRequestRemediation ? { canRequestRemediation: true } : {}),
		...(measure.nextRemediationTime
			? { nextRemediationTime: measure.nextRemediationTime }
			: {}),
		...(measure.rejectionCooldownSeconds
			? { rejectionCooldown: `${measure.rejectionCooldownSeconds}s` }
			: {}),
		...(measure.terminationGround
			? { terminationGround: `TERMINATION_GROUND_${measure.terminationGround}` }
			: {}),
		...(measure.appealDeadlineTime
			? { appealDeadlineTime: measure.appealDeadlineTime }
			: {}),
		...(measure.appealUnavailabilities &&
		measure.appealUnavailabilities.length > 0
			? {
					appealUnavailabilities: measure.appealUnavailabilities.map((u) =>
						unavailabilityJson("APPEAL_UNAVAILABLE_REASON_", u),
					),
				}
			: {}),
	};
}

export type MockKycStatus =
	| "NOT_STARTED"
	| "DRAFT"
	| "SUBMITTED"
	| "REJECTED"
	| "APPROVED";

export type MockOnboardingState =
	| "COMPLETED"
	| "ACTION_REQUIRED"
	| "IN_PROGRESS"
	| "LOCKED"
	| "UNKNOWN";

export type MockOnboardingAction =
	| "NONE"
	| "EDIT_PROFILE"
	| "SUBMIT_CERTIFICATION"
	| "START_PAYMENT_ONBOARDING"
	| "CONTACT_SUPPORT"
	| "EDIT_SHIPPING_FEE";

export interface MockOnboardingTask {
	id: "PROFILE" | "PLATFORM_REVIEW" | "PAYMENT_ACCOUNT" | "SHIPPING_FEE";
	state: MockOnboardingState;
	action: MockOnboardingAction;
	title: string;
	status: string;
}

export type MockPaymentAccountStatus =
	| "NOT_CREATED"
	| "UNDER_REVIEW"
	| "ACTION_REQUIRED"
	| "ENABLED"
	| "DISABLED";

const ONBOARDING_TITLE = {
	PROFILE: "商店資料",
	PLATFORM_REVIEW: "平台審核",
	PAYMENT_ACCOUNT: "收款帳戶",
	SHIPPING_FEE: "運費設定",
} as const;

function task(
	id: MockOnboardingTask["id"],
	state: MockOnboardingState,
	action: MockOnboardingAction,
	status: string,
): MockOnboardingTask {
	return { id, state, action, title: ONBOARDING_TITLE[id], status };
}

export function onboardingOf(flow: {
	status: MockKycStatus;
	paymentAccount?: { status: MockPaymentAccountStatus };
}): MockOnboardingTask[] {
	const profile = task(
		"PROFILE",
		"COMPLETED",
		"NONE",
		"店名、logo 與所在地都已填寫。",
	);
	const locked = task(
		"PAYMENT_ACCOUNT",
		"LOCKED",
		"NONE",
		"平台審核通過後才能設定收款帳戶。",
	);
	const shippingFee = task(
		"SHIPPING_FEE",
		"ACTION_REQUIRED",
		"EDIT_SHIPPING_FEE",
		"尚未設定運費。",
	);
	switch (flow.status) {
		case "NOT_STARTED":
			return [
				profile,
				task(
					"PLATFORM_REVIEW",
					"ACTION_REQUIRED",
					"SUBMIT_CERTIFICATION",
					"還沒有送出商家認證申請。",
				),
				locked,
				shippingFee,
			];
		case "DRAFT":
			return [
				profile,
				task(
					"PLATFORM_REVIEW",
					"ACTION_REQUIRED",
					"SUBMIT_CERTIFICATION",
					"商家認證申請還是草稿，尚未送出。",
				),
				locked,
				shippingFee,
			];
		case "REJECTED":
			return [
				profile,
				task(
					"PLATFORM_REVIEW",
					"ACTION_REQUIRED",
					"SUBMIT_CERTIFICATION",
					"商家認證申請需要修改，修改後請重新送出。",
				),
				locked,
				shippingFee,
			];
		case "SUBMITTED":
			return [
				profile,
				task(
					"PLATFORM_REVIEW",
					"IN_PROGRESS",
					"NONE",
					"商家認證申請審核中，你不需要做任何事。",
				),
				locked,
				shippingFee,
			];
		case "APPROVED": {
			const review = task(
				"PLATFORM_REVIEW",
				"COMPLETED",
				"NONE",
				"商家認證已通過。",
			);
			switch (flow.paymentAccount?.status ?? "ENABLED") {
				case "ENABLED":
					return [
						profile,
						review,
						task("PAYMENT_ACCOUNT", "COMPLETED", "NONE", "收款帳戶已啟用。"),
						shippingFee,
					];
				case "ACTION_REQUIRED":
					return [
						profile,
						review,
						task(
							"PAYMENT_ACCOUNT",
							"ACTION_REQUIRED",
							"START_PAYMENT_ONBOARDING",
							"提供身分與銀行資料後即可開始收款。資料由金流商收集，平台不經手。",
						),
						shippingFee,
					];
				case "UNDER_REVIEW":
					return [
						profile,
						review,
						task(
							"PAYMENT_ACCOUNT",
							"IN_PROGRESS",
							"NONE",
							"金流商審核中，你不需要做任何事。",
						),
						shippingFee,
					];
				case "DISABLED":
					return [
						profile,
						review,
						task(
							"PAYMENT_ACCOUNT",
							"ACTION_REQUIRED",
							"CONTACT_SUPPORT",
							"金流商目前無法啟用你的收款帳戶，請聯絡客服。",
						),
						shippingFee,
					];
				default:
					return [
						profile,
						review,
						task(
							"PAYMENT_ACCOUNT",
							"IN_PROGRESS",
							"NONE",
							"正在建立收款帳戶，通常幾分鐘內完成。",
						),
						shippingFee,
					];
			}
		}
	}
}

export async function mockMyOnboarding(
	page: Page,
	tasks: MockOnboardingTask[] | "error",
): Promise<void> {
	await page.route(GET_MY_ONBOARDING_URL, (route) => {
		if (tasks === "error") {
			void fulfillConnectError(route, "internal", "mock onboarding failure");
			return;
		}
		void fulfillConnect(route, {
			tasks: tasks.map((t) => ({
				id: `ONBOARDING_TASK_ID_${t.id}`,
				state: `ONBOARDING_TASK_STATE_${t.state}`,
				action: `ONBOARDING_ACTION_${t.action}`,
				title: { locale: "zh-TW", message: t.title },
				status: { locale: "zh-TW", message: t.status },
			})),
			complete: tasks
				.filter((t) => t.id === "PLATFORM_REVIEW" || t.id === "PAYMENT_ACCOUNT")
				.every((t) => t.state === "COMPLETED"),
		});
	});
}

export async function mockMyKyc(
	page: Page,
	flow: {
		status: MockKycStatus;
		paymentAccount?: {
			status: MockPaymentAccountStatus;
			payoutsActive?: boolean;
		};
		contactEmail?: {
			email: string;
			source: "VERIFIED" | "SELF_ENTERED";
		} | null;

		onboarding?: MockOnboardingTask[] | "error";
	},
): Promise<void> {
	await page.route(GET_CONTACT_EMAIL_URL, (route) => {
		const contact =
			flow.contactEmail === undefined
				? { email: "seller@example.com", source: "VERIFIED" as const }
				: flow.contactEmail;
		void fulfillConnect(
			route,
			contact
				? {
						contactEmail: {
							email: contact.email,
							source: `CONTACT_EMAIL_SOURCE_${contact.source}`,
						},
					}
				: {},
		);
	});
	await page.route(GET_MY_KYC_URL, (route) => {
		if (flow.status === "NOT_STARTED") {
			void fulfillConnectError(route, "not_found", "尚未申請");
			return;
		}
		void fulfillConnect(route, {
			application: {
				id: "1",
				status: `KYC_STATUS_${flow.status}`,
			},
		});
	});
	await mockMyOnboarding(page, flow.onboarding ?? onboardingOf(flow));
	await page.route(LIST_MY_SHIPPING_PROFILES_URL, (route) => {
		void fulfillConnect(route, { profiles: [] });
	});
	await page.route(LIST_SHIPPING_ZONE_TEMPLATES_URL, (route) => {
		void fulfillConnect(route, {
			templates: [],
			enabledRegionCodes: ["TW"],
		});
	});
	await page.route(CREATE_MY_SHIPPING_PROFILE_URL, (route) => {
		const profile = connectRequestMessage(route).profile;
		void fulfillConnect(route, {
			profile: {
				...(typeof profile === "object" && profile !== null
					? (profile as Record<string, unknown>)
					: {}),
				profileId: "1",
				etag: "1",
			},
		});
	});
	await page.route(REFRESH_MY_PAYMENT_ACCOUNT_URL, (route) => {
		void fulfillConnect(route, {});
	});
	await page.route(GET_MY_PAYMENT_ACCOUNT_URL, (route) => {
		const account =
			flow.paymentAccount ??
			(flow.status === "APPROVED" ? { status: "ENABLED" as const } : null);
		if (!account) {
			void fulfillConnectError(route, "not_found", "尚無收款帳戶");
			return;
		}
		void fulfillConnect(route, {
			account: {
				status: `PAYMENT_ACCOUNT_STATUS_${account.status}`,
				payoutsActive: account.payoutsActive ?? account.status === "ENABLED",
			},
		});
	});
}

export interface MockDashboard {
	revenue?: { current: number; previous: number };
	productViews?: { current: number; previous: number };
	newFollowers?: { current: number; previous: number };
	orderStatusCounts?: {
		pendingShipmentCount: number;
		inProgressCount: number;
		closedCount: number;
		aftersalesCount: number;
	};
}

function dashboardJson(d: MockDashboard) {
	return {
		dashboard: {
			currentPeriod: {
				firstDate: { year: 2026, month: 9, day: 30 },
				lastDate: { year: 2026, month: 10, day: 6 },
			},
			previousPeriod: {
				firstDate: { year: 2026, month: 9, day: 23 },
				lastDate: { year: 2026, month: 9, day: 29 },
			},
			...(d.revenue
				? {
						sales: {
							revenue: {
								current: String(d.revenue.current),
								previous: String(d.revenue.previous),
							},
						},
					}
				: {}),
			...(d.newFollowers
				? { followers: { total: 0, newFollowers: d.newFollowers } }
				: {}),
			...(d.productViews ? { productViews: d.productViews } : {}),
			...(d.orderStatusCounts
				? { orderStatusCounts: d.orderStatusCounts }
				: {}),
		},
	};
}

export async function mockMyDashboard(
	page: Page,
	dashboard: MockDashboard,
): Promise<void> {
	await page.route(GET_MY_DASHBOARD_URL, (route) => {
		void fulfillConnect(route, dashboardJson(dashboard));
	});
}

function listMeasuresStateOf(route: Route): string {
	const request = route.request();
	let raw: string | null = null;
	if (request.method() === "GET") {
		raw = new URL(request.url()).searchParams.get("message");
	} else {
		raw = request.postData();
	}
	if (!raw) return "MEASURE_STATE_UNSPECIFIED";
	const parsed = JSON.parse(raw) as { state?: string };
	return parsed.state ?? "MEASURE_STATE_UNSPECIFIED";
}

export interface MeasuresMock {
	set: (measures: readonly MockMeasure[]) => void;

	readonly requestedStates: () => readonly string[];
}

export async function mockMyMeasures(
	page: Page,
	initial: readonly MockMeasure[] = [],
): Promise<MeasuresMock> {
	let measures = initial;
	const states: string[] = [];
	await page.route(LIST_MY_MEASURES_URL, (route) => {
		const state = listMeasuresStateOf(route);
		states.push(state);
		const matched = measures.filter(
			(m) =>
				state === "MEASURE_STATE_UNSPECIFIED" ||
				`MEASURE_STATE_${m.state}` === state,
		);
		void fulfillConnect(route, { measures: matched.map(measureJson) });
	});
	return {
		set: (next) => {
			measures = next;
		},
		requestedStates: () => states,
	};
}

export type MockStoreOpeningReason =
	| "TERMINATED"
	| "SUSPENDED"
	| "ACCOUNT_DELETING"
	| "STORE_EXISTS";

export async function mockStoreOpening(
	page: Page,
	unavailabilities: readonly MockUnavailability<MockStoreOpeningReason>[] = [],
): Promise<{ readonly getCount: () => number }> {
	let count = 0;
	await page.route(GET_MY_STORE_OPENING_URL, (route) => {
		count += 1;
		void fulfillConnect(
			route,
			unavailabilities.length === 0
				? { canApplyStore: true }
				: {
						unavailabilities: unavailabilities.map((u) =>
							unavailabilityJson("STORE_OPENING_UNAVAILABLE_REASON_", u),
						),
					},
		);
	});
	return { getCount: () => count };
}

export async function mockMyStore(
	page: Page,
	store: MockStore,
): Promise<{ readonly getCount: () => number }> {
	let count = 0;
	await page.route(GET_MY_STORE_URL, (route) => {
		count += 1;
		void fulfillConnect(route, myStoreJson(store));
	});
	return { getCount: () => count };
}

const CONNECT_ERROR_STATUS = {
	invalid_argument: 400,
	failed_precondition: 400,
	unauthenticated: 401,
	permission_denied: 403,
	not_found: 404,
	already_exists: 409,
	aborted: 409,
	resource_exhausted: 429,
	internal: 500,
	unavailable: 503,
} as const;

function stringField(fieldNumber: number, text: string): Buffer {
	return Buffer.concat([
		Buffer.from([(fieldNumber << 3) | 2, Buffer.byteLength(text)]),
		Buffer.from(text),
	]);
}

function errorDetail(type: string, ...fields: Buffer[]) {
	return {
		type,
		value: Buffer.concat(fields).toString("base64").replace(/=+$/, ""),
	};
}

export function errorInfoDetail(reason: string) {
	return errorDetail(
		"google.rpc.ErrorInfo",
		stringField(1, reason),
		stringField(2, "hawkr"),
	);
}

export function localizedMessageDetail(message: string) {
	return errorDetail(
		"google.rpc.LocalizedMessage",
		stringField(1, "zh-TW"),
		stringField(2, message),
	);
}

function buyerMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.buyer\\.v1alpha1\\.BuyerAppService/${method}(?:\\?|$)`,
	);
}
export const GET_PROFILE_URL = buyerMethod("GetProfile");
export const LIST_ADDRESSES_URL = buyerMethod("ListAddresses");

function cartMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.cart\\.v1alpha1\\.CartAppService/${method}(?:\\?|$)`,
	);
}

async function mockCartDefaults(page: Page): Promise<void> {
	await page.route(cartMethod("GetCart"), (route) => {
		void fulfillConnect(route, { cart: { groups: [], totalQuantity: 0 } });
	});
}

export interface MockBuyerAddress {
	id: string;
	receiverName: string;
	receiverPhone: string;
	locality: string;
	addressLine: string;
	defaultAddress?: boolean;
}

export async function mockBuyerAddresses(
	page: Page,
	addresses: readonly MockBuyerAddress[],
): Promise<void> {
	await page.route(LIST_ADDRESSES_URL, (route) => {
		void fulfillConnect(route, {
			addresses: addresses.map((a) => ({
				id: a.id,
				receiverName: a.receiverName,
				receiverPhone: a.receiverPhone,
				postalAddress: {
					regionCode: "TW",
					administrativeArea: a.locality.slice(0, 5),
					locality: a.locality,
					addressLines: [a.addressLine],
				},
				defaultAddress: a.defaultAddress ?? false,
				etag: `etag-${a.id}`,
			})),
			nextPageToken: "",
			enabledRegionCodes: ["TW"],
		});
	});
}

export interface MockStoreCard {
	id: string;
	storeCode?: string;
	name?: string;
	status?:
		| "STORE_CARD_STATUS_OPEN"
		| "STORE_CARD_STATUS_PAUSED"
		| "STORE_CARD_STATUS_CLOSED";
}

export async function mockStoreCards(
	page: Page,
	cards: readonly MockStoreCard[] = [],
) {
	await page.route(
		/\/api\/connect\/hawkr\.seller\.v1alpha1\.SellerPublicService\/BatchGetStores(?:\?|$)/,
		(route) => {
			const raw = new URL(route.request().url()).searchParams.get("message");
			const ids: string[] = raw ? (JSON.parse(raw).ids ?? []) : [];
			void fulfillConnect(route, {
				stores: cards.filter((card) => ids.includes(card.id)),
			});
		},
	);
	await page.route(
		/\/api\/connect\/hawkr\.discovery\.v1alpha1\.DiscoveryPublicService\/SuggestRecommendedSellers(?:\?|$)/,
		(route) => {
			void fulfillConnect(route, { sellers: [] });
		},
	);
}

async function mockBuyerDefaults(page: Page, accountId: string) {
	await page.route(GET_PROFILE_URL, (route) => {
		void fulfillConnect(route, {
			profile: { id: accountId, displayName: "測試買家", etag: "etag-profile" },
		});
	});
	const empty: ReadonlyArray<readonly [string, Record<string, unknown>]> = [
		[
			"ListAddresses",
			{ addresses: [], nextPageToken: "", enabledRegionCodes: ["TW"] },
		],
		["ListMemberCards", { memberCards: [], nextPageToken: "" }],
		["ListFavorites", { favorites: [], nextPageToken: "", totalSize: 0 }],
		["ListFollows", { follows: [], nextPageToken: "", totalSize: 0 }],
		["ListVisits", { visits: [], nextPageToken: "" }],
		["ListBlockedStores", { blockedStores: [], nextPageToken: "" }],
		["ListBlockedBuyers", { blockedBuyers: [], nextPageToken: "" }],
	];
	for (const [method, body] of empty) {
		await page.route(buyerMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
}

function crmMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.crm\\.v1alpha1\\.CrmAppService/${method}(?:\\?|$)`,
	);
}

async function mockCrmDefaults(page: Page): Promise<void> {
	const empty: ReadonlyArray<readonly [string, Record<string, unknown>]> = [
		["ListCustomers", { customers: [], nextPageToken: "" }],
		["ListTags", { tags: [] }],
	];
	for (const [method, body] of empty) {
		await page.route(crmMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
}

export async function mockShippingOptionDefaults(page: Page): Promise<void> {
	await page.route(LIST_MY_SHIPPING_OPTIONS_URL, (route) => {
		void fulfillConnect(route, {
			options: [{ optionId: "1", name: "標準運費", etag: "1", zoneCount: 0 }],
		});
	});
}

export async function mockCouponDefaults(
	page: Page,
	role: "buyer" | "seller",
): Promise<void> {
	const empty: ReadonlyArray<readonly [string, Record<string, unknown>]> =
		role === "buyer"
			? [["ListMyVouchers", { vouchers: [], nextPageToken: "" }]]
			: [
					[
						"ListCampaigns",
						{
							campaigns: [],
							nextPageToken: "",
							maxActiveCampaigns: 5,
							activeCampaigns: 0,
						},
					],
				];
	for (const [method, body] of empty) {
		await page.route(couponMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
}

export function fulfillConnectError(
	route: Route,
	code: keyof typeof CONNECT_ERROR_STATUS,
	message: string = code,
	headers?: Record<string, string>,
	details?: ReadonlyArray<{ type: string; value: string }>,
): Promise<void> {
	return route.fulfill({
		status: CONNECT_ERROR_STATUS[code],
		contentType: "application/json",
		headers,
		body: JSON.stringify({ code, message, ...(details ? { details } : {}) }),
	});
}

export async function mockGuestSession(page: Page): Promise<void> {
	await page.route(GET_SESSION_URL, (route) => {
		void fulfillConnectError(route, "unauthenticated");
	});
}

export function fulfillConnect(
	route: Route,
	body: unknown = {},
	headers?: Record<string, string>,
): Promise<void> {
	return route.fulfill({
		status: 200,
		contentType: "application/json",
		headers,
		body: JSON.stringify(body),
	});
}

export function enforcementJson(overrides: Record<string, unknown> = {}) {
	return {
		id: "enforcement-1",
		kind: "ENFORCEMENT_KIND_ACCOUNT_SUSPENSION",
		state: "ENFORCEMENT_STATE_ACTIVE",
		category: "POLICY_CATEGORY_SPAM",
		statement: "路由測試平台說明",
		createTime: "2026-01-01T00:00:00Z",
		canAppeal: true,
		appealDeadline: "2026-07-04T00:00:00Z",
		...overrides,
	};
}

export interface GatewayMockOptions {
	identity?: MockIdentity;

	session?: "identity" | "guest";

	needsOnboarding?: boolean;

	storeOpeningUnavailabilities?: readonly MockUnavailability<MockStoreOpeningReason>[];

	measures?: readonly MockMeasure[];

	appStatus?: number;
}

export interface GatewayMockState {
	appActiveRole: string | null;
}

async function mockReviewDefaults(page: Page): Promise<void> {
	const empty: Array<[string, unknown]> = [
		["ReviewAppService/ListMyReviews", { reviews: [], nextPageToken: "" }],
		["ReviewPublicService/ListProductReviews", { reviews: [] }],
		["ReviewPublicService/ListStoreReviews", { reviews: [] }],
		[
			"ReviewPublicService/GetProductReviewStats",
			{ count: 0, average: 0, distribution: [] },
		],
		[
			"ReviewPublicService/GetStoreReviewStats",
			{ count: 0, average: 0, distribution: [] },
		],
	];
	for (const [method, body] of empty) {
		await page.route(
			new RegExp(`/api/connect/hawkr\\.review\\.v1alpha1\\.${method}(?:\\?|$)`),
			(route) => {
				void fulfillConnect(route, body);
			},
		);
	}
}

export function orderingMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.ordering\\.v1alpha1\\.OrderingAppService/${method}(?:\\?|$)`,
	);
}

async function mockSellerProcurementDefaults(page: Page): Promise<void> {
	await page.route(
		/\/api\/connect\/hawkr\.procurement\.v1alpha1\.SellerProcurementAppService\/ListSellerPublications(?:\?|$)/,
		(route) => {
			void fulfillConnect(route, { publications: [], nextPageToken: "" });
		},
	);
}

async function mockOrderingDefaults(page: Page): Promise<void> {
	const empty: ReadonlyArray<readonly [string, Record<string, unknown>]> = [
		["ListOrders", { orders: [], nextPageToken: "" }],
		["GetOrderStatusCounts", {}],
		["ListAfterSales", { afterSales: [], nextPageToken: "" }],
		["ListSellerAfterSales", { afterSales: [], nextPageToken: "" }],
		["ListSellerOrders", { orders: [], nextPageToken: "" }],
		["GetSellerOrderStatusCounts", {}],
	];
	for (const [method, body] of empty) {
		await page.route(orderingMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
}

function chatMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.chat\\.v1alpha1\\.ChatAppService/${method}(?:\\?|$)`,
	);
}

export interface MockChatConversation {
	id: string;
	peerId: string;
	peerName: string;
	unreadCount?: number;
	lastText?: string;
}

export async function mockChatConversations(
	page: Page,
	side: "buyer" | "store",
	rows: readonly MockChatConversation[],
): Promise<void> {
	const conversations = rows.map((r) => ({
		id: r.id,
		...(side === "buyer"
			? { store: { id: r.peerId, name: r.peerName } }
			: { buyer: { id: r.peerId, name: r.peerName } }),
		unreadCount: String(r.unreadCount ?? 0),
		lastMessageTime: "2026-09-05T00:00:00Z",
		...(r.lastText
			? { preview: { kind: "MESSAGE_KIND_TEXT", text: r.lastText } }
			: {}),
		peerReadSeq: "0",
	}));
	await page.route(
		chatMethod(
			side === "buyer" ? "ListConversations" : "ListStoreConversations",
		),
		(route) => {
			void fulfillConnect(route, { conversations, nextPageToken: "" });
		},
	);
}

function fulfillConnectStreamError(
	route: Route,
	code: string,
	message: string,
): Promise<void> {
	const payload = Buffer.from(JSON.stringify({ error: { code, message } }));
	const frame = Buffer.alloc(5 + payload.length);
	frame.writeUInt8(0x02, 0);
	frame.writeUInt32BE(payload.length, 1);
	payload.copy(frame, 5);
	return route.fulfill({
		status: 200,
		contentType: "application/connect+json",
		body: frame,
	});
}

async function mockProcurementDefaults(page: Page): Promise<void> {
	await page.route(
		/\/api\/connect\/hawkr\.procurement\.v1alpha1\.BuyerProcurementAppService\/ListConversations(?:\?|$)/,
		(route) => {
			void fulfillConnect(route, { conversations: [], nextPageToken: "" });
		},
	);
}

async function mockChatDefaults(page: Page): Promise<void> {
	const empty: Array<[string, unknown]> = [
		["ListConversations", { conversations: [], nextPageToken: "" }],
		["ListStoreConversations", { conversations: [], nextPageToken: "" }],
		["ListMessages", { messages: [], hasMore: false, peerReadSeq: "0" }],
		["GetUnreadCount", { unreadCount: "0" }],
		["GetStoreUnreadCount", { unreadCount: "0" }],
		["GetPresence", { presences: [] }],
		["GetStorePresence", { presences: [] }],
		["MarkConversationRead", {}],
		["MarkAllRead", {}],
		["MarkAllStoreRead", {}],
	];
	for (const [method, body] of empty) {
		await page.route(chatMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
	for (const method of ["StreamEvents", "StreamStoreEvents"]) {
		await page.route(chatMethod(method), (route) => {
			void fulfillConnectStreamError(
				route,
				"not_found",
				"mock: no chat stream",
			);
		});
	}
}

async function mockNotificationDefaults(page: Page): Promise<void> {
	const unary: Array<[string, unknown]> = [
		["ListInboxItems", { items: [], nextPageToken: "", totalSize: 0 }],
		["GetUnreadCount", { unreadCount: 0 }],
		["MarkInboxItemRead", {}],
		["MarkAllInboxItemsRead", { updatedCount: 0 }],
		["BatchDeleteInboxItems", {}],
		["GetNotificationPreferences", { entries: [] }],
	];
	for (const [method, body] of unary) {
		await page.route(
			new RegExp(
				`/api/connect/hawkr\\.notification\\.v1alpha1\\.NotificationAppService/${method}(?:\\?|$)`,
			),
			(route) => {
				void fulfillConnect(route, body);
			},
		);
	}
	let served = false;
	await page.route(
		/\/api\/connect\/hawkr\.notification\.v1alpha1\.NotificationAppService\/WatchNotifications(?:\?|$)/,
		(route) => {
			if (served) return;
			served = true;
			const envelope = (flags: number, json: unknown): Buffer => {
				const payload = Buffer.from(JSON.stringify(json));
				const frame = Buffer.alloc(5 + payload.length);
				frame.writeUInt8(flags, 0);
				frame.writeUInt32BE(payload.length, 1);
				payload.copy(frame, 5);
				return frame;
			};
			void route.fulfill({
				status: 200,
				contentType: "application/connect+json",
				body: Buffer.concat([
					envelope(0x00, { inbox: { unreadCount: 0 } }),
					envelope(0x02, {}),
				]),
			});
		},
	);
}

export function delegationMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.delegation\\.v1alpha1\\.DelegationAppService/${method}(?:\\?|$)`,
	);
}

async function mockSellerCatalogDefaults(page: Page): Promise<void> {
	const empty: ReadonlyArray<readonly [string, Record<string, unknown>]> = [
		["CountMyProducts", { count: "0", defaultLowStockThreshold: 5 }],
		["ListMyProducts", { products: [], nextPageToken: "" }],
	];
	for (const [method, body] of empty) {
		await page.route(sellerCatalogMethod(method), (route) => {
			void fulfillConnect(route, body);
		});
	}
	await page.route(delegationMethod("ListMyDelegationSessions"), (route) => {
		void fulfillConnect(route, { sessions: [], nextPageToken: "" });
	});
}

async function mockCatalogPublicDefaults(page: Page): Promise<void> {
	await page.route(catalogPublicMethod("GetProductFilterOptions"), (route) => {
		void fulfillConnect(route, {
			categories: [],
			onSaleProductCount: 0,
			totalSize: 0,
			totalSizeIsLowerBound: false,
		});
	});
}

async function mockSocialDefaults(page: Page): Promise<void> {
	const empty: Array<[RegExp, unknown]> = [
		[socialMethod("SocialPublicService", "ListPosts"), { posts: [] }],
		[
			socialMethod("SocialPublicService", "SuggestTrendingPosts"),
			{ posts: [] },
		],
		[socialMethod("SocialPublicService", "SuggestTrendingTags"), { tags: [] }],
		[socialMethod("SocialPublicService", "SuggestTags"), { tags: [] }],
		[socialMethod("SocialAppService", "ListMyPosts"), { posts: [] }],
		[
			socialMethod("SocialAppService", "GetStoreSocialSummary"),
			{ postCounts: [] },
		],
	];
	for (const [url, body] of empty) {
		await page.route(url, (route) => {
			void fulfillConnect(route, body);
		});
	}
}

async function mockEarningsDefaults(
	page: Page,
	hasStore: boolean,
): Promise<void> {
	await page.route(GET_MY_PAYOUT_STORES_URL, (route) => {
		void fulfillConnect(route, {
			stores: hasStore
				? [
						{
							storeId: "1",
							storeName: "路由測試商店",
							storeCode: "route-test",
							createTime: "2026-01-01T00:00:00Z",
							status: "STORE_STATUS_ACTIVE",
						},
					]
				: [],
		});
	});
	for (const method of [
		"GetMyEarningsBalances",
		"GetMyEarningsSummary",
		"ListMyEarningsEntries",
		"ListMyPayoutTransfers",
	]) {
		await page.route(sellerMethod(method), (route) => {
			void fulfillConnect(route, {});
		});
	}
	await page.route(sellerMethod("CreatePayoutViewSession"), (route) => {
		void fulfillConnectError(route, "failed_precondition", "尚未開通");
	});
}

export async function setupGatewayMocks(
	page: Page,
	opts: GatewayMockOptions = {},
): Promise<GatewayMockState> {
	const identity: MockIdentity = opts.identity ?? {
		accountId: "1",
		roles: ["buyer"],
	};
	const appStatus = opts.appStatus ?? 200;
	const state: GatewayMockState = { appActiveRole: null };

	await page.route(`${API}/app/**`, (route) => {
		state.appActiveRole = route.request().headers()["x-active-role"] ?? null;
		route.fulfill({
			status: appStatus,
			contentType: "application/json",
			body: JSON.stringify(
				appStatus === 401
					? { code: 401, message: "missing or invalid credentials" }
					: { code: 0, data: {} },
			),
		});
	});

	if (opts.needsOnboarding !== undefined) {
		const needsOnboarding = opts.needsOnboarding;
		await page.route(GET_MY_STORE_URL, (route) => {
			void fulfillConnect(
				route,
				myStoreJson({
					id: identity.accountId,
					onboardingCompleted: !needsOnboarding,
				}),
			);
		});
	} else if (!identity.roles.includes("seller")) {
		await mockMyStore(page, { id: identity.accountId });
	}

	await mockBuyerDefaults(page, identity.accountId);
	await mockCartDefaults(page);
	await mockStoreCards(page);
	await mockMyDashboard(page, {});
	await mockSocialDefaults(page);
	await mockCatalogPublicDefaults(page);
	await mockReviewDefaults(page);
	await mockOrderingDefaults(page);
	await mockSellerProcurementDefaults(page);
	await mockChatDefaults(page);
	await mockProcurementDefaults(page);
	await mockNotificationDefaults(page);
	await mockCrmDefaults(page);
	await mockSellerCatalogDefaults(page);
	for (const role of new Set(identity.roles)) {
		await mockCouponDefaults(page, role);
	}
	await page.route(couponPublicMethod("ListClaimableCampaigns"), (route) => {
		void fulfillConnect(route, { campaigns: [], nextPageToken: "" });
	});
	if (identity.roles.includes("seller")) await mockShippingOptionDefaults(page);

	await mockMyMeasures(page, opts.measures ?? []);

	await page.route(LIST_MY_INQUIRIES_URL, (route) => {
		void fulfillConnect(route, {});
	});

	await page.route(LIST_MY_REPORTS_URL, (route) => {
		void fulfillConnect(route, {});
	});
	await page.route(GET_MY_REPORT_URL, (route) => {
		void fulfillConnect(route, {
			report: {
				id: "route-report-1",
				target: { kind: "REPORT_TARGET_KIND_STORE", id: "route-store-1" },
				storeName: "路由測試商店",
				category: "POLICY_CATEGORY_FRAUD",
				description: "路由測試檢舉內容",
				createTime: "2026-01-01T00:00:00Z",
			},
			submissions: [
				{
					category: "POLICY_CATEGORY_FRAUD",
					description: "路由測試檢舉內容",
					createTime: "2026-01-01T00:00:00Z",
				},
			],
			canSupplement: true,
			supplementMax: 10,
		});
	});

	await page.route(LIST_MY_ENFORCEMENTS_URL, (route) => {
		void fulfillConnect(route, {});
	});
	await page.route(GET_MY_ENFORCEMENT_URL, (route) => {
		void fulfillConnect(route, {
			enforcement: enforcementJson({ id: "route-enforcement-1" }),
		});
	});

	await page.route(LIST_BLOCKED_BUYERS_URL, (route) => {
		void fulfillConnect(route, {});
	});

	await mockStoreOpening(page, opts.storeOpeningUnavailabilities ?? []);
	await mockEarningsDefaults(page, identity.roles.includes("seller"));

	await page.route(LIST_LINKED_IDENTITIES_URL, (route) => {
		void fulfillConnect(route, {
			identities: [{ provider: "LOGIN_PROVIDER_GOOGLE" }],
		});
	});

	if (opts.session === "identity") {
		await signInWithSessionCookie(page, identity);
	}

	return state;
}
