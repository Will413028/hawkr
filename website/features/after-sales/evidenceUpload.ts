import type { PhotoUpload } from "@/features/after-sales/components/AfterSalePhotoUploader";
import { uploadSecureDocument } from "@/lib/media/secure-upload";

const AFTER_SALE_EVIDENCE_DOC_TYPE = "after_sale_evidence";

export const uploadAfterSaleEvidence: PhotoUpload = async (
	file,
	onProgress,
) => {
	const result = await uploadSecureDocument(
		file,
		AFTER_SALE_EVIDENCE_DOC_TYPE,
		onProgress,
	);
	return { token: result.stagedToken, previewUrl: URL.createObjectURL(file) };
};
