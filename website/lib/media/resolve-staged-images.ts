import type {
	ProductImageDraft,
	ProductImageInput,
} from "@/lib/products/seller-repo";
import { resolveCdnUrl } from "./cdn";
import { uploadImageFile } from "./upload";

export function gallerySignature(images: ProductImageDraft[]): string {
	return JSON.stringify(
		images.map((i) => [i.assetId ?? "", i.url, i.stagedToken ?? ""]),
	);
}

export async function resolveStagedImages(
	images: ProductImageDraft[],
): Promise<ProductImageInput[]> {
	const out = await Promise.all(
		images.map(async (img): Promise<ProductImageInput> => {
			if (img.stagedToken) return { stagedToken: img.stagedToken };
			if (img.assetId) return { assetId: img.assetId };
			const sourceUrl = resolveCdnUrl(img.url);
			const res = await fetch(sourceUrl);
			if (!res.ok) {
				throw new Error(`無法下載既有圖片 ${sourceUrl} (HTTP ${res.status})`);
			}
			const blob = await res.blob();
			const file = new File([blob], `existing-${Date.now()}.jpg`, {
				type: blob.type || "image/jpeg",
			});
			const asset = await uploadImageFile(file);
			return { stagedToken: asset.stagedToken };
		}),
	);
	return out;
}
