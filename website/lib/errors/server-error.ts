import type { ConnectError } from "@connectrpc/connect";

export class ServerError extends Error {
	override name = "ServerError";
	readonly connect: ConnectError;
	constructor(connect: ConnectError) {
		super("server rejected the request", { cause: connect });
		this.connect = connect;
	}
}
