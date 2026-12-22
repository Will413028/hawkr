import * as React from "react";
import type { AttachedImage } from "./reference-images";

export type ReferenceImageDraft = ReturnType<typeof useReferenceImageDraft>;

export function useReferenceImageDraft(
	revisionId: string,
	saved: AttachedImage[] | undefined,
) {
	const [draft, setDraft] = React.useState<{
		revisionId: string;
		images: AttachedImage[];
	} | null>(null);
	const [uploading, setUploading] = React.useState(false);
	const changed = draft !== null && draft.revisionId === revisionId;
	return {
		images: changed ? draft.images : (saved ?? []),
		changed,
		uploading,
		setUploading,
		setImages: (images: AttachedImage[]) => setDraft({ revisionId, images }),
	};
}
