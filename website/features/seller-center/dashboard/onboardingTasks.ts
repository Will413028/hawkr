import {
	type GetMyOnboardingResponse,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskState,
	type OnboardingTask as ServerOnboardingTask,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	sellerOnboardingActionButton,
	sellerOnboardingTaskIdDescription,
	sellerOnboardingTaskIdPanelDescription,
	sellerOnboardingTaskIdPanelTitle,
} from "@hawkr/ui-text/keys";
import type { AppIconName } from "@/components/shared/AppIcon";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";
import { CERT_PAGE_HREF } from "@/lib/seller/cert-gate";
import { CONTACT_HREF } from "@/lib/seller/payment-account";
import type { MyStore } from "@/lib/seller/store";
import type { SellerOnboardingTaskId } from "./dashboardUiStore";

export type OnboardingTaskGroup = "required" | "recommended";

/** 任務的下一步：換頁。 */
export type OnboardingNext = { kind: "link"; href: string; label: string };

export interface OnboardingTask {
	id: SellerOnboardingTaskId;
	group: OnboardingTaskGroup;
	title: string;
	description: string;
	panelTitle: string;
	panelDescription: string;
	/** Omitted when the task leaves nothing to do — the panel then shows
	 * status only, with no action button. */
	next?: OnboardingNext;
	icon: AppIconName;
	completed: boolean;
	statusLabel: string;
	locked?: boolean;
}

export const ONBOARDING_GROUP_LABEL: Record<OnboardingTaskGroup, string> = {
	required: "公開前必須",
	recommended: "建議完成",
};

/**
 * 必要任務只有圖示與路由 id 是 client 的（依任務 id，不依狀態，是分支）；描述與面板文字取自共用文案目錄，
 * 標題、狀態句、狀態與下一步都來自伺服器的 `GetMyOnboarding`（D26、D27）。
 */
const REQUIRED_PRESENTATION: Readonly<
	Partial<Record<OnboardingTaskId, Pick<OnboardingTask, "id" | "icon">>>
> = {
	[OnboardingTaskId.PROFILE]: { id: "profile", icon: "home" },
	[OnboardingTaskId.PLATFORM_REVIEW]: { id: "platform_review", icon: "shield" },
	[OnboardingTaskId.PAYMENT_ACCOUNT]: { id: "payment_account", icon: "wallet" },
	[OnboardingTaskId.SHIPPING_FEE]: { id: "shipping_fee", icon: "truck" },
};

/** action 對到網頁的位置（網頁與 App 的位置不同，路由是 client 的）；按鈕文字由共用文案目錄依 action 決定。 */
function nextOf(
	ut: UiText,
	action: OnboardingAction,
): OnboardingNext | undefined {
	const label = optionalText(ut, sellerOnboardingActionButton(action));
	if (label === undefined) return undefined;
	switch (action) {
		case OnboardingAction.EDIT_PROFILE:
			return { kind: "link", href: "/seller-center/me", label };
		case OnboardingAction.SUBMIT_CERTIFICATION:
		case OnboardingAction.START_PAYMENT_ONBOARDING:
			return { kind: "link", href: CERT_PAGE_HREF, label };
		case OnboardingAction.CONTACT_SUPPORT:
			return { kind: "link", href: CONTACT_HREF, label };
		case OnboardingAction.EDIT_SHIPPING_FEE:
			return { kind: "link", href: "/seller-center/me/shipping", label };
		default:
			return undefined;
	}
}

/** 沒有專屬呈現的必要任務（伺服器新增的 id）：圖示是中性的預設，id 是由伺服器 id 組的。 */
function genericRequiredPresentation(
	task: ServerOnboardingTask,
): Pick<OnboardingTask, "id" | "icon"> {
	return { id: `required_${task.id}`, icon: "activity" };
}

function requiredTaskOf(
	ut: UiText,
	task: ServerOnboardingTask,
): OnboardingTask | undefined {
	if (task.id === OnboardingTaskId.UNSPECIFIED) return undefined;
	const presentation =
		REQUIRED_PRESENTATION[task.id] ?? genericRequiredPresentation(task);
	return {
		...presentation,
		description:
			optionalText(ut, sellerOnboardingTaskIdDescription(task.id)) ?? "",
		panelTitle:
			optionalText(ut, sellerOnboardingTaskIdPanelTitle(task.id)) ??
			task.title?.message ??
			"",
		panelDescription:
			optionalText(ut, sellerOnboardingTaskIdPanelDescription(task.id)) ??
			task.status?.message ??
			"",
		group: "required",
		title: task.title?.message ?? "",
		statusLabel: task.status?.message ?? "",
		completed: task.state === OnboardingTaskState.COMPLETED,
		locked: task.state === OnboardingTaskState.LOCKED,
		next: nextOf(ut, task.action),
	};
}

function buildRecommendedTasks({
	my,
	productCount,
}: {
	my: MyStore | null;
	productCount: number | null;
}): OnboardingTask[] {
	const productsDone = (productCount ?? 0) > 0;
	const hasDescription = (my?.store?.description ?? "").trim() !== "";

	return [
		{
			id: "product",
			group: "recommended",
			title: "上架商品",
			description: "建立第一個可購買商品。",
			panelTitle: "上架第一個商品",
			panelDescription:
				"完成商品圖片、規格、售價、庫存與配送方式後，買家就能開始下單。",
			next: {
				kind: "link",
				href: "/seller-center/products/new",
				label: "新增商品",
			},
			icon: "bag",
			completed: productsDone,
			statusLabel: productsDone ? "已上架" : "待上架",
		},
		{
			id: "description",
			group: "recommended",
			title: "商店介紹",
			description: "說明你賣什麼、產地與品牌故事。",
			panelTitle: "完成商店介紹",
			panelDescription: "一段話告訴買家你是誰、種了什麼、為什麼買你的。",
			next: { kind: "link", href: "/seller-center/me", label: "去設定" },
			icon: "edit",
			completed: hasDescription,
			statusLabel: hasDescription ? "已完成" : "待完成",
		},
	];
}

/**
 * 必要任務取自伺服器的開通摘要（`onboarding`，還沒讀到或讀取失敗是 null：沒有必要任務）；建議任務由 client 組（D31 Q1）。
 */
export function buildOnboardingTasks({
	ut,
	my,
	onboarding,
	productCount,
}: {
	ut: UiText;
	my: MyStore | null;
	onboarding: GetMyOnboardingResponse | null;
	productCount: number | null;
}): OnboardingTask[] {
	const required = (onboarding?.tasks ?? []).flatMap((task) => {
		const built = requiredTaskOf(ut, task);
		return built ? [built] : [];
	});
	return [...required, ...buildRecommendedTasks({ my, productCount })];
}
