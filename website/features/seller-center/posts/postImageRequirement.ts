"use client";

import { toast } from "@/lib/feedback/toast";

export const POST_IMAGE_REQUIRED_MESSAGE = "請先補上照片";
export const POST_IMAGE_REQUIRED_DESCRIPTION =
	"每則動態至少需要 1 張照片才能發布。";

export function showPostImageRequiredToast(
	description = POST_IMAGE_REQUIRED_DESCRIPTION,
): void {
	toast.warning(POST_IMAGE_REQUIRED_MESSAGE, {
		description,
		id: "post-image-required",
	});
}
