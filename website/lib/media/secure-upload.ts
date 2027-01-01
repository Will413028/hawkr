import { createClient } from "@connectrpc/connect";
import { uploadSecureFile } from "@hawkr/api/connect/upload";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { webClientHeaders } from "@/lib/config/app-version";
import { authedTransport } from "@/lib/connect/transport";
import { CodedError } from "@/lib/errors/coded";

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
		throw new CodedError("upload.imageOrPdfOnly");
	}
	if (file.size > DEFAULT_MAX_BYTES) {
		throw new CodedError("upload.tooLarge", { size: formatBytes(file.size) });
	}
	const client = createClient(MediaAppService, authedTransport());
	const { stagedToken } = await uploadSecureFile(client, file, {
		onProgress,
		headers: webClientHeaders(),
	});
	return { stagedToken, referenceId: stagedToken };
}

function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`;
	if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
	return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
