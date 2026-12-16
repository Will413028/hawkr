import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	FavoriteSchema,
	FollowSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { CartStoreGroupSchema } from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { ConversationSchema } from "@hawkr/api/gen/hawkr/chat/v1alpha1/chat_pb";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { PostSchema } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { conversationFromProto } from "../lib/chat/map";
import { mapProduct } from "../lib/market/listFilters";
import { normalizeMemberCard } from "../lib/member-cards/repo";
import { normalizeOrder } from "../lib/orders/repo";
import { postToListItem } from "../lib/posts/repo";
import { storeCardView } from "../lib/seller/storeCardView";

const CANONICAL = "https://media.example.com/i/avatar/canonical.png";
const LEGACY = "https://legacy.example/avatar.png";

function cartStore(logoUriTemplate: string | undefined) {
	return create(CartStoreGroupSchema, {
		store: create(StoreCardSchema, {
			id: "seller-1",
			storeCode: "canonical-store",
			name: "Canonical Store",
			status: StoreCardStatus.OPEN,
			logo: logoUriTemplate ? { uriTemplate: logoUriTemplate } : undefined,
		}),
	});
}

test("merchant logo normalizers use only each endpoint's canonical logo field", () => {
	const storeCardText = {
		paused: "paused",
		closed: "closed",
		closedStore: "closed",
	};
	const cartLogo = storeCardView(
		cartStore(CANONICAL).store,
		storeCardText,
	)?.logoUrl;
	assert.equal(cartLogo, CANONICAL);
	assert.equal(
		storeCardView(cartStore(undefined).store, storeCardText)?.logoUrl,
		"",
	);

	const product = mapProduct(
		{
			id: "product-1",
			name: "Product",
			seller: { name: "Canonical Store", logoUrl: ` ${CANONICAL} ` },
			sellerAvatarUrl: LEGACY,
			logo_url: LEGACY,
		} as Parameters<typeof mapProduct>[0],
		0,
	);
	assert.equal(product.sellerAvatar, CANONICAL);
	assert.equal(
		mapProduct(
			{
				id: "product-2",
				name: "Product",
				seller: { name: "Legacy Store", logoUrl: " " },
				sellerAvatarUrl: LEGACY,
				logo_url: LEGACY,
			} as Parameters<typeof mapProduct>[0],
			1,
		).sellerAvatar,
		"",
	);

	const favorite = create(FavoriteSchema, {
		product: {
			id: "product-1",
			store: { id: "seller-1", logo: { uriTemplate: CANONICAL } },
		},
	});
	assert.equal(favorite.product?.store?.logo?.uriTemplate, CANONICAL);
	assert.equal(
		create(FavoriteSchema, {
			product: { id: "product-2", store: { id: "seller-2" } },
		}).product?.store?.logo,
		undefined,
	);

	const memberCard = normalizeMemberCard({
		sellerId: "seller-1",
		logoUrl: ` ${CANONICAL} `,
		seller_logo_url: LEGACY,
		seller_logo: LEGACY,
		logo: LEGACY,
		avatar: LEGACY,
	});
	assert.equal(memberCard.sellerLogo, CANONICAL);
	assert.equal(
		normalizeMemberCard({
			sellerId: "seller-2",
			logoUrl: " ",
			seller_logo: LEGACY,
		}).sellerLogo,
		"",
	);

	const order = normalizeOrder({
		order_no: "order-1",
		logoUrl: ` ${CANONICAL} `,
		sellerAvatarUrl: LEGACY,
		seller_logo_url: LEGACY,
		seller: { logo_url: LEGACY, logoUrl: LEGACY },
	});
	assert.equal(order.sellerLogo, CANONICAL);
	assert.equal(
		normalizeOrder({
			order_no: "order-2",
			logoUrl: " ",
			sellerAvatarUrl: LEGACY,
			seller_logo_url: LEGACY,
			seller: { logo_url: LEGACY },
		}).sellerLogo,
		undefined,
	);

	const post = postToListItem(
		create(PostSchema, {
			id: "post-1",
			store: { id: "seller-1", logo: { uriTemplate: CANONICAL } },
		}),
	);
	assert.equal(post.logoKey, CANONICAL);
	assert.equal(
		postToListItem(
			create(PostSchema, { id: "post-2", store: { id: "seller-1" } }),
		).logoKey,
		"",
	);

	const follow = create(FollowSchema, {
		store: {
			id: "seller-1",
			name: "Canonical Store",
			logo: { uriTemplate: CANONICAL },
		},
	});
	assert.equal(follow.store?.logo?.uriTemplate, CANONICAL);
	assert.equal(
		create(FollowSchema, { store: { id: "seller-2" } }).store?.logo,
		undefined,
	);

	const conversation = conversationFromProto(
		create(ConversationSchema, {
			id: "c1",
			store: {
				id: "seller-1",
				name: "Canonical Store",
				logo: {
					uriTemplate: "https://media.example.com/i/{preset}/canonical.png",
				},
			},
		}),
		"buyer",
	);
	assert.equal(conversation.logo_url, CANONICAL);
	assert.equal(
		conversationFromProto(
			create(ConversationSchema, {
				id: "c2",
				store: { id: "seller-2", name: "No Logo Store" },
			}),
			"buyer",
		).logo_url,
		undefined,
	);
});
