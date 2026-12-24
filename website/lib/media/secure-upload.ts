import { createClient } from "@connectrpc/connect";
import { UploadError, uploadSecureFile } from "@hawkr/api/connect/upload";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { authedTransport } from "@/lib/connect/transport";
import { UserFacingError } from "@/lib/errors/user-facing-error";

export interface SecureUploadResult {
	stagedToken: string;

	referenceId: string;
}

const DEFAULT_MAX_BYTES = 10 * 1024 * 1024;

export async function uploadSecureDocument(
	file: File,
	_docType: string,
	onProgress?: (ratio: number) => void,
): Promise<SecureUploadResult> {
	if (!file.type.startsWith("image/") && file.type !== "application/pdf") {
		throw new UserFacingError("僅支援圖片或 PDF 檔案");
	}
	if (file.size > DEFAULT_MAX_BYTES) {
		throw new UserFacingError(
			`檔案太大（${formatBytes(file.size)}），請壓縮到 10 MB 以下再試`,
		);
	}
	const client = createClient(MediaAppService, authedTransport());
	const { stagedToken } = await uploadSecureFile(client, file, {
		onProgress,
	}).catch((err: unknown) => {
		if (
			err instanceof UploadError &&
			!(err.kind === "chunk_failed" && err.status === undefined)
		) {
			throw new UserFacingError(err.message, { cause: err });
		}
		throw err;
	});
	return { stagedToken, referenceId: stagedToken };
}

function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`;
	if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
	return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
