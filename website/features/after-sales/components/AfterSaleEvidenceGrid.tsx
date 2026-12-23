"use client";

import type { AfterSaleEvidence } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppImage from "@/components/shared/AppImage";
import { Dialog } from "@/components/ui/Dialog";

export function AfterSaleEvidenceGrid({
	photos,
}: {
	photos: ReadonlyArray<AfterSaleEvidence>;
}) {
	const t = useTranslations("afterSales");
	const [active, setActive] = React.useState<string | null>(null);

	if (!photos.length) {
		return <p className="m-0 text-sm text-foreground-soft">{t("noPhotos")}</p>;
	}

	return (
		<>
			<div className="flex flex-wrap gap-2">
				{photos.map((photo, i) => (
					<button
						type="button"
						key={photo.id}
						onClick={() => setActive(photo.url)}
						className="relative w-20 h-20 rounded-hkui-md overflow-hidden border border-divider bg-content2 transition-transform hover:scale-[1.03] focus:outline-none focus-visible:ring-2 focus-visible:ring-hkui-primary"
						aria-label={t("photoAlt", { index: i + 1 })}
					>
						<AppImage
							src={photo.url}
							alt={t("photoAlt", { index: i + 1 })}
							fill
							unoptimized
							sizes="80px"
							className="object-cover"
						/>
					</button>
				))}
			</div>
			<Dialog
				open={active !== null}
				onClose={() => setActive(null)}
				size="lg"
				showCloseButton
			>
				{active && (
					// biome-ignore lint/performance/noImgElement: private evidence needs the browser's session cookie and intrinsic size
					<img
						src={active}
						alt={t("photoAlt", { index: 1 })}
						className="w-full h-auto max-h-[70vh] object-contain rounded-hkui-md"
					/>
				)}
			</Dialog>
		</>
	);
}
