"use client";

import { toast } from "@/lib/feedback/toast";

export function showPostImageRequiredToast(
	title: string,
	description: string,
): void {
	toast.warning(title, { description, id: "post-image-required" });
}
