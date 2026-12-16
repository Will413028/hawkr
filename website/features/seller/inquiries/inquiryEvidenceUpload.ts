import type { PhotoUpload } from "@/features/after-sales/components/AfterSalePhotoUploader";
import { uploadSecureDocument } from "@/lib/media/secure-upload";

export const INQUIRY_EVIDENCE_DOC_TYPE = "inquiry_evidence";

export const uploadInquiryEvidence: PhotoUpload = async (file, onProgress) => {
	const result = await uploadSecureDocument(
		file,
		INQUIRY_EVIDENCE_DOC_TYPE,
		onProgress,
	);
	return { token: result.stagedToken, previewUrl: URL.createObjectURL(file) };
};
