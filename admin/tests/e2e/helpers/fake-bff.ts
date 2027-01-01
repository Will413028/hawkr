import {
	create,
	type DescMessage,
	type DescMethodUnary,
	fromJsonString,
	type MessageInitShape,
	type MessageShape,
	toJsonString,
} from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	codeToHttpStatus,
	errorToJsonBytes,
} from "@connectrpc/connect/protocol-connect";
import type { Page } from "@playwright/test";

type Handler = (message: string) => string;

export class FakeBff {
	private readonly handlers = new Map<string, Handler>();
	private readonly failing = new Set<string>();
	private readonly requests = new Map<string, unknown[]>();
	readonly unhandled: string[] = [];

	on<I extends DescMessage, O extends DescMessage>(
		method: DescMethodUnary<I, O>,
		respond: (request: MessageShape<I>) => MessageInitShape<O>,
	) {
		const path = pathOf(method);
		this.handlers.set(path, (message) => {
			const request = fromJsonString(method.input, message);
			this.requests.set(path, [...(this.requests.get(path) ?? []), request]);
			if (this.failing.has(path))
				throw new ConnectError("injected failure", Code.Internal);
			return toJsonString(
				method.output,
				create(method.output, respond(request)),
			);
		});
	}

	fail(method: DescMethodUnary) {
		this.failing.add(pathOf(method));
	}

	recover(method: DescMethodUnary) {
		this.failing.delete(pathOf(method));
	}

	lastRequest<I extends DescMessage, O extends DescMessage>(
		method: DescMethodUnary<I, O>,
	): MessageShape<I> | undefined {
		return this.requests.get(pathOf(method))?.at(-1) as
			| MessageShape<I>
			| undefined;
	}

	async install(page: Page) {
		await page.route("**/api/bff/**", async (route) => {
			const request = route.request();
			const url = new URL(request.url());
			const path = url.pathname.replace("/api/bff/", "");
			try {
				const handler = this.handlers.get(path);
				if (!handler) {
					this.unhandled.push(path);
					throw new ConnectError("no fake for this method", Code.Unimplemented);
				}
				const message =
					request.method() === "GET"
						? Buffer.from(
								url.searchParams.get("message") ?? "{}",
								url.searchParams.get("base64") === "1" ? "base64url" : "utf8",
							).toString("utf8")
						: (request.postData() ?? "{}");
				await route.fulfill({
					status: 200,
					contentType: "application/json",
					body: handler(message),
				});
			} catch (raw) {
				const error = ConnectError.from(raw);
				await route.fulfill({
					status: codeToHttpStatus(error.code),
					contentType: "application/json",
					body: Buffer.from(errorToJsonBytes(error, undefined)),
				});
			}
		});
	}
}

function pathOf(method: DescMethodUnary) {
	return `${method.parent.typeName}/${method.name}`;
}
