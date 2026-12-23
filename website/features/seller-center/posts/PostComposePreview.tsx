"use client";

import { useTranslations } from "next-intl";
import { highlightHashtags } from "./highlightHashtags";
import type { mapProductSummaries } from "./productPickerAdapter";

export default function PostComposePreview({
	sellerName,
	time,
	content,
	image,
	product,
}: {
	sellerName: string;
	time: string;
	content: string;
	image: string | null;
	product: ReturnType<typeof mapProductSummaries>[number] | null;
}) {
	const t = useTranslations("seller.postComposer");
	const name = sellerName || t("store");
	return (
		<aside className="post-compose__preview" aria-label={t("previewLabel")}>
			<header className="post-compose__preview-head">
				<strong>{t("previewTitle")}</strong>
				<span>{t("previewHint")}</span>
			</header>
			<article className="post-compose__preview-card">
				<header className="post-compose__preview-author">
					<span className="post-compose__preview-avatar" aria-hidden="true">
						{name.slice(0, 1)}
					</span>
					<span>
						<strong>{name}</strong>
						<small data-testid="post-preview-time">{time}</small>
					</span>
				</header>
				{image ? (
					// biome-ignore lint/performance/noImgElement: 預覽來源是本機 blob 或 CDN 動態網址。
					<img className="post-compose__preview-image" src={image} alt="" />
				) : null}
				<p className="post-compose__preview-content">
					{content.trim()
						? highlightHashtags(content.trim())
						: t("previewEmpty")}
				</p>
				{product ? (
					<div className="post-compose__preview-product">
						{product.imageUrl ? (
							// biome-ignore lint/performance/noImgElement: 商品縮圖是 CDN 動態網址。
							<img src={product.imageUrl} alt="" />
						) : null}
						<span>
							<strong>{product.name}</strong>
							<small>{product.price.effectiveText}</small>
						</span>
					</div>
				) : null}
			</article>
		</aside>
	);
}
