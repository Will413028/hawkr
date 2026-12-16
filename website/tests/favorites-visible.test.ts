import assert from "node:assert/strict";
import { test } from "node:test";
import { create } from "@bufbuild/protobuf";
import { FavoriteSchema } from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	displayableFavorites,
	isDisplayableFavorite,
	isUnreachableFavorite,
} from "../lib/favorites/visible";

function favorite(id: string, product: Record<string, unknown> = {}) {
	return create(FavoriteSchema, {
		product: {
			id,
			name: "彰化溪州珍珠芭樂",
			image: { uriTemplate: "https://media.example/i/{preset}/product.png" },
			availability: ProductAvailability.IN_STOCK,
			...product,
		},
	});
}

test("only active products with a name and image appear in the overview rail", () => {
	assert.equal(isDisplayableFavorite(favorite("1")), true);
	assert.equal(isDisplayableFavorite(favorite("2", { deleted: true })), false);
	assert.equal(
		isDisplayableFavorite(
			favorite("3", { availability: ProductAvailability.OUT_OF_STOCK }),
		),
		false,
	);
	assert.equal(isDisplayableFavorite(favorite("4", { name: " " })), false);
	assert.equal(
		isDisplayableFavorite(favorite("5", { image: undefined })),
		false,
	);
});

test("the overview count matches its rendered list", () => {
	const items = [
		favorite("1"),
		favorite("2", { deleted: true }),
		favorite("3"),
	];
	assert.deepEqual(
		displayableFavorites(items).map((item) => item.product?.id),
		["1", "3"],
	);
});

test("a favorite the buyer can no longer open is unreachable, sold-out or discontinued ones stay reachable", () => {
	assert.equal(
		isUnreachableFavorite(favorite("1", { visible: true }).product),
		false,
	);
	assert.equal(
		isUnreachableFavorite(
			favorite("2", {
				visible: true,
				availability: ProductAvailability.DISCONTINUED,
			}).product,
		),
		false,
	);
	assert.equal(
		isUnreachableFavorite(favorite("3", { visible: false }).product),
		true,
	);
	assert.equal(
		isUnreachableFavorite(
			favorite("4", { visible: true, deleted: true }).product,
		),
		true,
	);
});
