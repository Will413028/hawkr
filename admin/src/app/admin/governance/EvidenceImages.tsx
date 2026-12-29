"use client";

import type { EvidenceImage } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { useState } from "react";
import { Button } from "@/components/UI";
import { documentSrc } from "@/lib/document-src";
import "@/styles/components/EvidenceImages.css";

function Thumbnail({ image, label }: { image: EvidenceImage; label: string }) {
	const [failed, setFailed] = useState(false);
	const src = documentSrc(image.viewUri);
	if (!src) return <li>{label}：無法讀取</li>;
	if (failed) {
		return (
			<li className="evidence-image-failed">
				<p role="status">圖片讀取失敗，剛送出的內容可能還在處理</p>
				<Button variant="outline" onClick={() => setFailed(false)}>
					重試
				</Button>
			</li>
		);
	}
	return (
		<li>
			<a href={src} target="_blank" rel="noopener noreferrer">
				<img
					src={src}
					alt={label}
					loading="lazy"
					onError={() => setFailed(true)}
				/>
			</a>
		</li>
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
				<Thumbnail
					key={image.viewUri || index}
					image={image}
					label={[`證據圖片 ${index + 1}`, image.alt]
						.filter(Boolean)
						.join("：")}
				/>
			))}
		</ul>
	);
}
