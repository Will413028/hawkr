import type { PhotoUpload } from "@/features/after-sales/components/AfterSalePhotoUploader";
import { uploadSecureDocument } from "@/lib/media/secure-upload";

export const APPEAL_EVIDENCE_DOC_TYPE = "appeal_evidence";

export const uploadAppealEvidence: PhotoUpload = async (file, onProgress) => {
	const result = await uploadSecureDocument(
		file,
		APPEAL_EVIDENCE_DOC_TYPE,
		onProgress,
	);
	return { token: result.stagedToken, previewUrl: URL.createObjectURL(file) };
};
