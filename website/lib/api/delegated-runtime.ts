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
			`The delegated workspace cannot call the seller endpoint ${path}; use the transport of the data scope.`,
		);
		this.name = "DelegatedRuntimeTransportError";
	}
}
