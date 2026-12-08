"use client";

import type { Image } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import { useState } from "react";
import { type ImagePreset, imageUri } from "@/utils/image";

export default function ProspectBrandImage({
	image,
	preset,
	preview,
	alt,
	empty,
	className,
}: {
	image?: Image;
	preset: ImagePreset;
	preview?: string;
	alt: string;
	empty: string;
	className: string;
}) {
	const [failedSource, setFailedSource] = useState<string>();
	const src = preview ?? imageUri(image, preset);
	return (
		<div className={className}>
			{src && failedSource !== src ? (
				// biome-ignore lint/performance/noImgElement: image gateway URL and local file preview; no image optimizer fetch.
				<img
					src={src}
					alt={alt}
					onError={() => setFailedSource(src)}
					referrerPolicy="no-referrer"
				/>
			) : (
				<span>{src ? "圖片無法載入" : empty}</span>
			)}
		</div>
	);
}
