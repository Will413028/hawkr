"use client";

import { errorRef } from "@/lib/errors/coded";
import { toast } from "@/lib/feedback/toast";
import type { FormActionResult } from "@/lib/forms/action-result";
import { clientErrorText } from "@/lib/i18n/error-ref-text";

type ActionToastCopy = {
	success?: string;
	error?: string;
};

export function toastActionResult<T>(
	result: FormActionResult<T>,
	copy: ActionToastCopy = {},
) {
	if (result.ok) {
		toast.success(result.message ?? copy.success ?? "操作完成");
		return;
	}

	toast.error(
		result.message ??
			copy.error ??
			clientErrorText(errorRef("common.actionFailed")),
	);
}
