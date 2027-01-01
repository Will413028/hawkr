"use client";

import { createClient } from "@connectrpc/connect";
import {
	type RejectReason,
	uploadPublicFile,
	uploadSecureFile,
} from "@hawkr/api/connect/upload";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { mediaRejectReason } from "@hawkr/ui-text/keys";
import { adminClientHeaders } from "@/lib/app-version";
import { adminTransport } from "@/lib/connect/transport";
import { staffTextOrUnknown } from "@/lib/ui-text";

export class MediaRejectedError extends Error {
	readonly reason: RejectReason;
	constructor(reason: RejectReason) {
		super(staffTextOrUnknown(mediaRejectReason(reason)));
		this.name = "MediaRejectedError";
		this.reason = reason;
	}
}

export function uploadFailureText(caught: unknown, fallback: string): string {
	return caught instanceof MediaRejectedError ? caught.message : fallback;
}

export async function uploadImageToMedia(
	file: File,
	options: { isSecure?: boolean } = {},
): Promise<string> {
	const client = createClient(MediaAppService, adminTransport());
	if (options.isSecure) {
		const secure = await uploadSecureFile(client, file, {
			chunkPath: "/api/bff/api/files/secure_uploads",
			headers: adminClientHeaders(),
		});
		return secure.stagedToken;
	}
	const outcome = await uploadPublicFile(client, file);
	if (outcome.state === "rejected")
		throw new MediaRejectedError(outcome.reason);
	return outcome.stagedToken;
}
