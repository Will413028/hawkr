"use client";

import { validateProspectImage } from "@/lib/seller-prospect-media";
import { uploadImageToMedia } from "./media-upload";

export async function stageProspectImage(file: File): Promise<string> {
	const invalid = validateProspectImage(file);
	if (invalid) throw new Error(invalid);
	return uploadImageToMedia(file);
}
