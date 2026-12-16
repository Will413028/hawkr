import type { PostListItem } from "@/lib/api/openapi-types";

export function isPostHidden(
	p: Pick<PostListItem, "hiddenAt" | "takedownMeasureId">,
): boolean {
	return (
		Boolean(p.takedownMeasureId) ||
		(typeof p.hiddenAt === "number" && p.hiddenAt > 0)
	);
}
