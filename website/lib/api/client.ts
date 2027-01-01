export const AUTH_EXPIRED_EVENT = "hk-auth:expired";

export const SELLER_SUSPENDED_EVENT = "hk-seller:suspended";

export const ACCOUNT_SUSPENDED_EVENT = "hk-account:suspended";

export class ApiClientError extends Error {
	public status: number;
	public code?: number;
	public payload?: unknown;
	public apiMethod?: string;
	public apiEndpoint?: string;
	public apiMode?: "public" | "authed";
	public apiRole?: string;

	public reason: string;
	constructor(
		message: string,
		status: number,
		code?: number,
		payload?: unknown,
		reason?: string,
	) {
		super(message);
		this.status = status;
		this.code = code;
		this.payload = payload;
		this.reason = reason ?? "";
		this.name = "ApiClientError";
	}
}

export function emitSellerSuspended(detail: {
	path?: string;
	message?: string;
}) {
	if (typeof window === "undefined") return;
	window.dispatchEvent(new CustomEvent(SELLER_SUSPENDED_EVENT, { detail }));
}

export function emitAccountSuspended(detail: {
	path?: string;
	message?: string;
}) {
	if (typeof window === "undefined") return;
	window.dispatchEvent(new CustomEvent(ACCOUNT_SUSPENDED_EVENT, { detail }));
}
