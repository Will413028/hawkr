import type { PostListItem } from "@/lib/api/openapi-types";
import { socialAppClient } from "@/lib/connect/social";
import { createOwnerPostApi } from "@/lib/posts/owner";

export const PREVIEW_POSTS_PAGE_SIZE = 12;

export function fetchPreviewPosts(
	pageToken = "",
	api = createOwnerPostApi(socialAppClient()),
): Promise<{ items: PostListItem[]; nextPageToken: string }> {
	return api.listPublished(PREVIEW_POSTS_PAGE_SIZE, pageToken);
}
