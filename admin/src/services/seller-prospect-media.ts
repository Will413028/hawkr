"use client";

import { ShownError } from "@/lib/error-text";
import { validateProspectImage } from "@/lib/seller-prospect-media";
import { uploadImageToMedia } from "./media-upload";

export async function stageProspectImage(file: File): Promise<string> {
	const invalid = validateProspectImage(file);
	if (invalid) throw new ShownError(invalid);
	return uploadImageToMedia(file);
}
