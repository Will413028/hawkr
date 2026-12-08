import { InvoiceProviderAccountStatus } from "@/lib/codemeta";

export const PROVIDER_ACCOUNTS_ENDPOINT =
	"/api/v1/admin/invoices/provider_accounts";

export const PROVIDER_SYNC_TIMEOUT_MS = 130000;

export function createProviderIdempotencyKey(): string {
	const uuid =
		typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
			? crypto.randomUUID()
			: `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 12)}`;
	return `inv-provider-${uuid}`;
}

export const PROVIDER_STATE_CONFLICT_CODES = new Set([9322, 9333, 9336]);

export const PROVIDER_NOT_FOUND_CODE = 9330;

export const PROVIDER_CREDENTIAL_INVALID_CODE = 9331;

export const PROVIDER_UNAVAILABLE_CODE = 9332;

export function providerConflictText(code: number): string {
	if (code === 9322) {
		return "這條連線剛剛有新的變更，請重新確認後再操作一次。";
	}
	return "這條連線目前的狀態無法進行這個動作，畫面已更新。";
}

export type ProviderVerifyTone = "success" | "warning" | "danger";

export interface ProviderVerifyResult {
	tone: ProviderVerifyTone;
	text: string;
}

export function providerVerifyResultOf(status: string): ProviderVerifyResult {
	switch (status) {
		case InvoiceProviderAccountStatus.INVALID_CREDENTIAL:
			return {
				tone: "danger",
				text: "憑證驗證沒有通過：這組統一編號與 AppKey 在 AMEGO 不被接受。請賣家回「AMEGO 串接設定」重新輸入 AppKey。",
			};
		case InvoiceProviderAccountStatus.PROVIDER_REJECTED:
			return {
				tone: "danger",
				text: "AMEGO 拒絕了這組憑證。請賣家回「AMEGO 串接設定」重新輸入 AppKey，或先向 AMEGO 確認這個商戶是否已開通。",
			};
		case InvoiceProviderAccountStatus.PROVIDER_UNAVAILABLE:
			return {
				tone: "warning",
				text: "AMEGO 目前無法連線，這不是該賣家的設定問題。請稍後再測一次，不要請賣家更換 AppKey。",
			};
		case InvoiceProviderAccountStatus.CREDENTIAL_VERIFYING:
			return {
				tone: "warning",
				text: "AMEGO 尚未回覆驗證結果，稍後用「手動更新」看最新狀態。",
			};
		case InvoiceProviderAccountStatus.ACTIVE:
			return { tone: "success", text: "連線正常，憑證通過驗證。" };
		default:
			return {
				tone: "warning",
				text: "已完成檢查，目前的連線狀態顯示在下方。",
			};
	}
}

export const HEALTH_CHECK_HIDDEN_STATUSES = new Set<string>([
	InvoiceProviderAccountStatus.NOT_STARTED,
	InvoiceProviderAccountStatus.NOT_CONFIGURED,
	InvoiceProviderAccountStatus.REVOKED,
]);

export const DEACTIVATABLE_STATUSES = new Set<string>([
	InvoiceProviderAccountStatus.ACTIVE,
	InvoiceProviderAccountStatus.DEGRADED,
]);

export const REACTIVATABLE_STATUSES = new Set<string>([
	InvoiceProviderAccountStatus.SUSPENDED,
]);

export const REVOCABLE_STATUSES = new Set<string>([
	InvoiceProviderAccountStatus.ACTIVE,
	InvoiceProviderAccountStatus.DEGRADED,
	InvoiceProviderAccountStatus.SUSPENDED,
]);
