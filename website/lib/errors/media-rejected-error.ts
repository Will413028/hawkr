import type { RejectReason } from "@hawkr/api/connect/upload";

export class MediaRejectedError extends Error {
	override name = "MediaRejectedError";
	readonly reason: RejectReason;
	constructor(reason: RejectReason) {
		super("uploaded file was rejected");
		this.reason = reason;
	}
}
