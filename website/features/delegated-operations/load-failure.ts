import { Code, ConnectError } from "@connectrpc/connect";

export const DELEGATION_RESOURCE_NOT_OWNED = 9275;

export const DELEGATION_CAPABILITY_DENIED = 9262;

export type DelegatedLoadFailureKind =
	| "not-owned"
	| "denied"
	| "signed-out"
	| "temporary";

export function delegatedFailureCode(error: unknown): number | string | null {
	if (typeof error !== "object" || error === null) return null;
	const code = (error as { code?: unknown }).code;
	return typeof code === "number" || typeof code === "string" ? code : null;
}

export function classifyDelegatedLoadFailure(
	error: unknown,
): DelegatedLoadFailureKind {
	if (error instanceof ConnectError) {
		if (error.code === Code.NotFound) return "not-owned";
		if (error.code === Code.PermissionDenied) return "denied";
		if (error.code === Code.Unauthenticated) return "signed-out";
		return "temporary";
	}
	if ((error as { status?: unknown } | null)?.status === 401) {
		return "signed-out";
	}
	switch (delegatedFailureCode(error)) {
		case DELEGATION_RESOURCE_NOT_OWNED:
			return "not-owned";
		case DELEGATION_CAPABILITY_DENIED:
			return "denied";
		default:
			return "temporary";
	}
}

export interface DelegatedLoadFailureCopy {
	title: string;
	hint: string;

	retryable: boolean;
}

const DELEGATED_BATCH_FAILURE_TEXT: Record<number, string> = {
	9260: "缺少必填欄位或版本，這一筆沒有送出",
	9262: "本次工作階段沒有這項操作權限",
	9266: "賣家或另一位管理員已改過它，版本不符",
	9273: "操作過於頻繁，稍後再試這一筆",
	9275: "這筆資料不屬於本次代行的店家",
	9276: "整批未執行",
	9279: "稽核紀錄寫入失敗，這一筆沒有執行",
	9280: "代行服務暫時無法使用",
};

export function delegatedBatchFailureText(code: number): string {
	return DELEGATED_BATCH_FAILURE_TEXT[code] ?? `代碼 ${code}`;
}

export function delegatedProductLoadFailureCopy(
	kind: Exclude<DelegatedLoadFailureKind, "denied">,
): DelegatedLoadFailureCopy {
	if (kind === "signed-out") {
		return {
			title: "請重新登入",
			hint: "登入已失效，請重新整理本頁登入後再繼續。",
			retryable: false,
		};
	}
	if (kind === "not-owned") {
		return {
			title: "找不到這個商品",
			hint: "這個商品不存在，或不屬於本次代行的目標店家。代行只能操作工作階段綁定的那一家店；若是從別的分頁或書籤進來的，請回到商品管理重新選一次。",
			retryable: false,
		};
	}
	return {
		title: "暫時無法載入這個商品",
		hint: "代行服務目前沒有回應，商品資料沒有任何變動。請稍後重新載入；若持續失敗，回到商品管理或返回 ADM 重新建立工作階段。",
		retryable: true,
	};
}
