import * as React from "react";
import type { AttachedImage } from "./reference-images";

export function useDraftReferenceImages(
	requestId: string,
	saved: AttachedImage[] | undefined,
	send: (images: AttachedImage[]) => Promise<boolean>,
) {
	const [held, setHeld] = React.useState<{
		requestId: string;
		images: AttachedImage[];
	} | null>(null);
	const [uploading, setUploading] = React.useState(false);
	const [sending, setSending] = React.useState(false);
	const requestIdRef = React.useRef(requestId);
	requestIdRef.current = requestId;
	const unsent = held?.requestId === requestId ? held.images : null;

	const change = async (images: AttachedImage[], blocked: boolean) => {
		setHeld({ requestId, images });
		if (blocked || requestIdRef.current !== requestId) return;
		setSending(true);
		try {
			if (await send(images))
				setHeld((current) => (current?.images === images ? null : current));
		} finally {
			setSending(false);
		}
	};

	return {
		images: unsent ?? saved ?? [],
		unsent: unsent !== null,
		sending,
		uploading,
		setUploading,
		change,
		discard: () => setHeld(null),
	};
}
