"use client";

import type { EvidenceImage } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { useState } from "react";
import { Button } from "@/components/UI";
import { documentSrc } from "@/lib/document-src";
import "@/styles/components/EvidenceImages.css";

export function Thumbnail({ src, label }: { src?: string; label: string }) {
	const [failed, setFailed] = useState(false);
	if (!src) return <span>{label}：無法讀取</span>;
	if (failed) {
		return (
			<div className="evidence-image-failed">
				<p role="status">圖片讀取失敗，剛送出的內容可能還在處理</p>
				<Button variant="outline" onClick={() => setFailed(false)}>
					重試
				</Button>
			</div>
		);
	}
	return (
		<a href={src} target="_blank" rel="noopener noreferrer">
			<img
				src={src}
				alt={label}
				loading="lazy"
				onError={() => setFailed(true)}
			/>
		</a>
	);
}

export function EvidenceImages({
	images,
}: {
	images: readonly EvidenceImage[];
}) {
	if (images.length === 0) return <p>沒有圖片</p>;
	return (
		<ul className="evidence-images">
			{images.map((image, index) => (
				<li key={image.viewUri || index}>
					<Thumbnail
						src={documentSrc(image.viewUri)}
						label={[`證據圖片 ${index + 1}`, image.alt]
							.filter(Boolean)
							.join("：")}
					/>
				</li>
			))}
		</ul>
	);
}
