"use client";

import type { ProductDescriptionBlock } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import Image from "next/image";
import { imageUri } from "@/utils/image";

export default function DescriptionBlockView({
	block,
}: {
	block: ProductDescriptionBlock;
}) {
	const content = block.block;
	switch (content.case) {
		case "paragraph":
			return (
				<div className="description-block">
					<p>{content.value}</p>
				</div>
			);
		case "image": {
			const src = imageUri(content.value.image, "card");
			if (!src) return null;
			return (
				<div className="description-block">
					<Image
						src={src}
						alt={content.value.alt}
						width={800}
						height={600}
						unoptimized
						style={{ maxWidth: "100%", height: "auto", borderRadius: 10 }}
					/>
				</div>
			);
		}
		case "bulletList":
			return (
				<div className="description-block">
					<ul className="description-list">
						{content.value.items.map((item, i) => (
							<li key={`${i}-${item}`}>{item}</li>
						))}
					</ul>
				</div>
			);
		case "table":
			return (
				<div className="description-block" style={{ overflowX: "auto" }}>
					<table className="data-table">
						<tbody>
							{content.value.rows.map((row, ri) => (
								<tr key={ri}>
									{row.cells.map((cell, ci) => (
										<td key={`${ri}-${ci}`}>{cell}</td>
									))}
								</tr>
							))}
						</tbody>
					</table>
				</div>
			);
		default:
			return null;
	}
}
