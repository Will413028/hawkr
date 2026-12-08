import type { StoreCard } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { StoreCardStatus } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { imageUri } from "@/lib/media/image";
import { sellerPath } from "@/lib/seo/urls";

export interface StoreCardText {
	paused: string;
	closed: string;
	closedStore: string;
}

export type StoreCardLabel = "paused" | "closed";

export interface StoreCardView {
	id: string;
	name: string;
	logoUrl: string;
	label?: StoreCardLabel;
	labelText?: string;

	href: string;
}

export function storeCardView(
	card: StoreCard | undefined,
	text: StoreCardText,
): StoreCardView | undefined {
	if (!card) return undefined;
	const name = card.name?.trim() || text.closedStore;
	const logoUrl = imageUri(card.logo, "avatar") ?? "";
	switch (card.status) {
		case StoreCardStatus.OPEN:
			return {
				id: card.id,
				name,
				logoUrl,
				href: card.storeCode ? sellerPath(card.storeCode) : "",
			};
		case StoreCardStatus.PAUSED:
			return {
				id: card.id,
				name,
				logoUrl,
				label: "paused",
				labelText: text.paused,
				href: "",
			};
		case StoreCardStatus.CLOSED:
			return {
				id: card.id,
				name,
				logoUrl,
				label: "closed",
				labelText: text.closed,
				href: "",
			};
		default:
			return { id: card.id, name, logoUrl, href: "" };
	}
}
