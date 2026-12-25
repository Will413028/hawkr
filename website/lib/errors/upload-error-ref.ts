import type { UploadError } from "@hawkr/api/connect/upload";
import { type ErrorRef, errorRef } from "./coded";

export function uploadErrorRef(err: UploadError): ErrorRef | undefined {
	switch (err.kind) {
		case "aborted":
			return errorRef("upload.cancelled");
		case "put_failed":
			return err.status === undefined
				? errorRef("upload.networkFailed")
				: errorRef("upload.failed");
		case "chunk_failed":
			return err.chunkIndex !== undefined || err.status === 409
				? errorRef("upload.failed")
				: undefined;
		case "poll_timeout":
			return errorRef("upload.pollTimeout");
		case "unexpected_state":
			return errorRef("upload.failed");
	}
}
