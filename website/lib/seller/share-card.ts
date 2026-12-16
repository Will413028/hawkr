import { defaultLocale } from "@/lib/intl/locales";
import { resolveCdnUrl } from "@/lib/media/cdn";
import { sellerCardUrl } from "@/lib/seo/urls";

export interface SellerShareSource {
	storeId?: number | string | null;
	city?: string | null;

	coverImage?: string | null;

	coverUrl?: string | null;
	description?: string | null;
	district?: string | null;
	location?: string | null;
	logoUrl?: string | null;
	name?: string | null;
	prize?: string | null;
	sellerName?: string | null;
	storeName?: string | null;
}

export interface SellerShareCardData {
	sellerId: string;

	displayId: string;
	name: string;
	description: string;
	location: string;

	prize: string;
	avatarUrl: string;
	coverUrl: string;
	shareUrl: string;
	shareText: string;
}

function pickText(
	...values: Array<string | number | null | undefined>
): string {
	for (const value of values) {
		const text = String(value ?? "").trim();
		if (text) return text;
	}
	return "";
}

export function buildSellerShareUrl(sellerId: string): string {
	return sellerCardUrl(sellerId, defaultLocale);
}

export function buildSellerShareCardData(
	sellerId: string,
	seller: SellerShareSource | null | undefined,
	displayId?: string,
): SellerShareCardData {
	const name = pickText(
		seller?.name,
		seller?.storeName,
		seller?.sellerName,
		"Hawkr 商家",
	);
	const location =
		pickText(seller?.location) ||
		[seller?.city, seller?.district]
			.map((part) => String(part ?? "").trim())
			.filter(Boolean)
			.join(" ");
	const description = pickText(
		seller?.description,
		"前往 Hawkr 查看商家介紹與商品。",
	);
	const resolvedDisplayId = pickText(displayId) || sellerId;
	const shareUrl = buildSellerShareUrl(resolvedDisplayId);

	return {
		sellerId,
		displayId: resolvedDisplayId,
		name,
		location,
		description,
		prize: pickText(seller?.prize),
		avatarUrl: resolveCdnUrl(pickText(seller?.logoUrl)),
		coverUrl: resolveCdnUrl(pickText(seller?.coverImage, seller?.coverUrl)),
		shareUrl,
		shareText: `${name}\n${description}\n商店 ID：${resolvedDisplayId}\n${shareUrl}`,
	};
}
