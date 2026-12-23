let delegatedRuntime = false;

export function enterDelegatedRuntime(): () => void {
	if (typeof window === "undefined") return () => undefined;
	delegatedRuntime = true;
	return () => {
		delegatedRuntime = false;
	};
}

export function isDelegatedRuntime(): boolean {
	return delegatedRuntime;
}

export class DelegatedRuntimeTransportError extends Error {
	constructor(path: string) {
		super(
			`代行工作區禁止呼叫賣家端點（${path}）：代行工作區的資料一律用 scope 的 transport。`,
		);
		this.name = "DelegatedRuntimeTransportError";
	}
}
