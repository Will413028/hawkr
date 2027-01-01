import { Code, ConnectError } from "@connectrpc/connect";
import {
	codeToHttpStatus,
	errorToJson,
} from "@connectrpc/connect/protocol-connect";

export function connectOk(body: unknown = {}): Response {
	return new Response(JSON.stringify(body), {
		status: 200,
		headers: { "content-type": "application/json" },
	});
}

export function connectError(
	code: Code,
	message = Code[code],
	details: ConstructorParameters<typeof ConnectError>[3] = [],
): Response {
	const error = new ConnectError(message, code, undefined, details);
	return new Response(JSON.stringify(errorToJson(error, undefined)), {
		status: codeToHttpStatus(code),
		headers: { "content-type": "application/json" },
	});
}

export function sessionJson(id: string, account: { seller?: boolean } = {}) {
	return {
		account: {
			id,
			roles: account.seller ? ["ROLE_SELLER"] : [],
		},
	};
}

export function procedureOf(input: RequestInfo | URL): string {
	const url = new URL(
		typeof input === "string" || input instanceof URL ? input : input.url,
		"http://page.invalid",
	);
	const [service = "", method = ""] = url.pathname.split("/").slice(-2);
	return `${service.split(".").at(-1)}/${method}`;
}
