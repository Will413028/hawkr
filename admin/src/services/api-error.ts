export class ApiClientError extends Error {
	constructor(
		message: string,
		readonly code?: number,
		readonly traceId?: string,

		readonly data?: unknown,
	) {
		super(message);
		this.name = "ApiClientError";
	}
}
