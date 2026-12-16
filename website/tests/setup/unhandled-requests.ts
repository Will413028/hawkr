import { isLoopbackHost } from "./loopback.mjs";

export const unhandledRequests = {
	seen: [] as string[],

	record(request: Request): void {
		if (isLoopbackHost(new URL(request.url).hostname)) return;
		this.seen.push(`${request.method} ${request.url}`);
	},

	drain(): string[] {
		return this.seen.splice(0);
	},

	assertNone(): void {
		const requests = this.drain();
		if (requests.length === 0) return;
		throw new Error(
			`This test made request(s) no handler or stub answers; add one (tests/mocks/server.ts) or use a loopback address:\n${requests.join("\n")}`,
		);
	},
};
