import { reviewReviewAuthorAnonymousName } from "@hawkr/ui-text/keys";
import type { UiText } from "@/lib/i18n/ui-text";

export function reviewerName(
	ut: UiText,
	name: string | null | undefined,
): string {
	return name?.trim() || ut(reviewReviewAuthorAnonymousName());
}
