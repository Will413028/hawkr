import type { DelegationAuthorizationSource } from "./authorization";
import type {
	DelegatedAuditResourceType,
	DelegatedAuditResult,
	DelegatedAuditRiskLevel,
	DelegatedSessionStatus,
} from "./governance";
import type {
	DelegatedOperationCapability,
	DelegatedOperationState,
} from "./model";

export const DELEGATED_OPERATION_CAPABILITY_LABELS: Record<
	DelegatedOperationCapability,
	string
> = {
	"storefront.read": "查看店面內容",
	"storefront.write": "編輯店面內容",
	"products.read": "查看商品",
	"products.write": "編輯商品",
	"products.publish": "上架與下架商品",
	"products.delete": "刪除商品",
	"posts.read": "查看貼文",
	"posts.write": "編輯貼文",
	"posts.publish": "發布與下架貼文",
	"orders.read": "查看訂單（唯讀）",
	"media.upload": "上傳檔案",
};

export function delegationCapabilityLabel(value: string): string {
	return (
		DELEGATED_OPERATION_CAPABILITY_LABELS[
			value as DelegatedOperationCapability
		] ?? value
	);
}

export const DELEGATION_AUTHORIZATION_SOURCE_LABELS: Record<
	DelegationAuthorizationSource,
	string
> = {
	contract: "合作合約",
	ticket: "工單",
	platform_policy: "平台政策",
};

export const DELEGATION_AUTHORIZATION_SOURCE_HINTS: Record<
	DelegationAuthorizationSource,
	string
> = {
	contract: "填合約編號",
	ticket: "填工單或案件編號",
	platform_policy: "填政策文號",
};

export const DELEGATED_OPERATION_PROHIBITED_LABELS = [
	"備貨、出貨與物流狀態",
	"取消、退款與售後決策",
	"付款、結算、銀行與財務資料",
	"身分、認證、密碼與帳號安全",
] as const;

export const DELEGATED_AUDIT_RESULT_LABELS: Record<
	DelegatedAuditResult,
	string
> = {
	SUCCEEDED: "成功",
	FAILED: "失敗",
	PENDING: "結果未確認",
	REPLAYED: "重送（重播）",
};

export const DELEGATED_AUDIT_RESOURCE_TYPE_LABELS: Record<
	DelegatedAuditResourceType,
	string
> = {
	storefront: "店面",
	product: "商品",
	post: "內容",
	order: "訂單",
	media: "檔案",
};

export function delegatedAuditResourceDisplay(entry: {
	resourceName: string;
	resourceId: string;
}): string {
	if (entry.resourceName) return entry.resourceName;
	if (entry.resourceId) return `#${entry.resourceId}`;
	return "—";
}

export const DELEGATED_AUDIT_RISK_LABELS: Record<
	DelegatedAuditRiskLevel,
	string
> = {
	low: "一般",
	medium: "需留意",
	high: "風險操作",
};

export const DELEGATED_SESSION_STATUS_LABELS: Record<
	DelegatedSessionStatus,
	string
> = {
	active: "進行中",
	expired: "已結束",
	revoked: "已撤銷",
};

export function delegatedOperationStateCopy(state: DelegatedOperationState): {
	label: string;
	title: string;
	description: string;
} {
	switch (state) {
		case "active":
			return {
				label: "ADM 代行中",
				title: "代行工作區",
				description: "工作階段有效，所有動作會記錄在目前的 ADM 身分下。",
			};
		case "expiring":
			return {
				label: "代行即將到期",
				title: "工作階段即將到期",
				description: "請先完成並儲存目前工作；到期後會立即停止所有代行操作。",
			};
		case "expired":
			return {
				label: "代行已到期",
				title: "代行工作階段已到期",
				description:
					"已停止所有代行操作。請返回賣家資料後重新確認資格，再建立新的工作階段。",
			};
		case "revoked":
			return {
				label: "代行已撤銷",
				title: "代行權限已被撤銷",
				description:
					"伺服器已撤銷此工作階段，所有代行操作都已停止。請返回賣家資料確認原因。",
			};
		case "end_unknown":
			return {
				label: "結束結果待確認",
				title: "工作階段結束結果尚未確認",
				description:
					"為避免在狀態不明時繼續操作，已停止所有代行寫入。請重試結束，或返回賣家資料。",
			};
		case "target_mismatch":
			return {
				label: "目標不相符",
				title: "工作階段與目前店家不相符",
				description:
					"為避免操作錯誤店家，已停止所有代行操作。請返回賣家列表重新選擇目標。",
			};
		default:
			return {
				label: "代行不可用",
				title: "目前無法確認代行工作階段",
				description:
					"工作階段資料不完整或服務暫時無法使用，已停止所有代行操作。請稍後重試。",
			};
	}
}

export const DELEGATED_AUDIT_ACTION_POST_FREEZE_LABELS: Record<string, string> =
	{
		MEDIA_UPLOAD: "上傳檔案（被拒絕）",
		PRODUCT_DELETE: "刪除商品",
		PRODUCT_STOCK_ADJUST: "調整商品庫存",
		PRODUCT_STOCK_SET: "設定商品庫存",
		PRODUCT_DRAFT: "商品存為草稿",
	};
