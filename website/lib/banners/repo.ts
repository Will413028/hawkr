import type { Image } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import type {
	BannerAction as BannerActionPB,
	Banner as BannerPB,
} from "@hawkr/api/gen/hawkr/content/v1alpha1/content_pb";
import { contentPublicClient } from "@/lib/connect/content";

export type BannerAction =
	| { type: "popup" }
	| { type: "url"; url: string }
	| { type: "product" | "post"; id: string };

export interface Banner {
	id: string;
	title: string;

	previewImage?: Image;

	popupImage?: Image;
	action?: BannerAction;
	buttonText?: string;
}

function toAction(
	action: BannerActionPB | undefined,
): BannerAction | undefined {
	const kind = action?.kind;
	switch (kind?.case) {
		case "popup":
			return { type: "popup" };
		case "url": {
			const url = kind.value.trim();
			return url ? { type: "url", url } : undefined;
		}
		case "productId":
		case "postId": {
			const id = kind.value.trim();
			if (!id) return undefined;
			return { type: kind.case === "productId" ? "product" : "post", id };
		}
	}
	return undefined;
}

export function toBanner(b: BannerPB): Banner | null {
	if (!b.id || !b.previewImage) return null;
	return {
		id: b.id,
		title: b.title.trim(),
		previewImage: b.previewImage,
		popupImage: b.popupImage,
		action: toAction(b.action),
		buttonText: b.buttonText.trim() || undefined,
	};
}

export async function fetchBanners(): Promise<Banner[]> {
	const res = await contentPublicClient().listLiveBanners({});
	return res.banners.map(toBanner).filter((b): b is Banner => b !== null);
}
