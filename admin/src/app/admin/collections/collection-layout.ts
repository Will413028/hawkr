import type { DescMethod } from "@bufbuild/protobuf";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import {
	fieldMessage,
	type SubmitError,
	submitError,
} from "@hawkr/api/connect/submit";
import {
	type CollectionInputSchema,
	CollectionRuleFilterSchema,
	DeleteCollectionRequestSchema,
	UpdateCollectionRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import {
	type HomeBlockInput,
	ReplaceHomeLayoutRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/discovery/v1alpha1/discovery_pb";
import { HashtagMatch } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { type MoneyValue, minorToMoney } from "@hawkr/api/proto/money";
import type { Choice } from "@/components/search-select/types";
import { requireCurrency } from "@/lib/currency-choice";

export function collectionUpdateRequest(
	collectionId: string,
	etag: string,
	collection: MessageInitShape<typeof CollectionInputSchema>,
) {
	return create(UpdateCollectionRequestSchema, {
		collectionId,
		etag,
		collection,
	});
}

export function collectionDeleteRequest(collectionId: string, etag: string) {
	return create(DeleteCollectionRequestSchema, { collectionId, etag });
}

export function homeLayoutReplaceRequest(
	blocks: HomeBlockInput[],
	etag: string,
) {
	return create(ReplaceHomeLayoutRequestSchema, { blocks, etag });
}

export function moveHomeBlock<T>(blocks: T[], from: number, to: number): T[] {
	if (
		from < 0 ||
		to < 0 ||
		from >= blocks.length ||
		to >= blocks.length ||
		from === to
	) {
		return blocks;
	}
	const reordered = [...blocks];
	const [block] = reordered.splice(from, 1);
	reordered.splice(to, 0, block);
	return reordered;
}

export function exactFieldErrorAtPath(
	fields: Record<string, string>,
	path: string,
): string | undefined {
	return fields[path];
}

export type ManualProductEntry = { id: string; title: string };

export function moveProductId(
	productIds: string[],
	index: number,
	offset: number,
): string[] {
	const target = index + offset;
	if (index < 0 || target < 0 || target >= productIds.length) return productIds;
	const reordered = [...productIds];
	[reordered[index], reordered[target]] = [reordered[target], reordered[index]];
	return reordered;
}

export async function loadManualProductEntries(
	productIds: string[],
	lookup: (productId: string) => Promise<ManualProductEntry | undefined>,
): Promise<Record<string, ManualProductEntry>> {
	const entries = await Promise.all(
		productIds.map(async (productId) => {
			try {
				return [productId, await lookup(productId)] as const;
			} catch (caught) {
				if (caught instanceof ConnectError && caught.code === Code.NotFound)
					return [productId, undefined] as const;
				throw caught;
			}
		}),
	);
	return Object.fromEntries(
		entries.filter(
			(entry): entry is readonly [string, ManualProductEntry] =>
				entry[1] !== undefined,
		),
	);
}

export function manualProductRows(
	productIds: string[],
	entries: Record<string, ManualProductEntry>,
): ManualProductEntry[] {
	return productIds.map(
		(id) => entries[id] ?? { id, title: "商品資料無法讀取" },
	);
}

export function reindexHomeBlockFieldErrors<T extends { clientId: string }>(
	fields: Record<string, string>,
	previousBlocks: T[],
	nextBlocks: T[],
): Record<string, string> {
	const nextIndexById = new Map(
		nextBlocks.map((block, index) => [block.clientId, index]),
	);
	const previousIdByIndex = new Map(
		previousBlocks.map((block, index) => [index, block.clientId]),
	);
	const reindexed: Record<string, string> = {};
	for (const [path, message] of Object.entries(fields)) {
		const match = /^blocks\[(\d+)\](?:\.(.+))?$/.exec(path);
		if (!match) {
			reindexed[path] = message;
			continue;
		}
		const clientId = previousIdByIndex.get(Number(match[1]));
		const nextIndex = clientId ? nextIndexById.get(clientId) : undefined;
		if (nextIndex !== undefined) {
			const nextPath = match[2]
				? `blocks[${nextIndex}].${match[2]}`
				: `blocks[${nextIndex}]`;
			reindexed[nextPath] = message;
		}
	}
	return reindexed;
}

export class CollectionPriceFormatError extends Error {
	constructor(readonly field: string) {
		super(field);
	}
}

export function parseCollectionPrice(
	value: string,
	field: string,
	currency: string | undefined,
): MoneyValue | undefined {
	const input = value.trim();
	if (!input) return undefined;
	if (!/^-?\d+$/.test(input)) throw new CollectionPriceFormatError(field);
	return minorToMoney(requireCurrency(currency), BigInt(input));
}

export function collectionSubmitError(
	caught: unknown,
	defaults: DefaultErrorText,
	method: DescMethod,
	isManualCollection: boolean,
): SubmitError {
	const failure = submitError(caught, defaults, method);
	if (
		failure.kind === "message" &&
		isManualCollection &&
		ConnectError.from(caught).code === Code.NotFound
	) {
		return {
			kind: "fields",
			fields: { "collection.product_ids": failure.message },
		};
	}
	return failure;
}

export function fieldErrorAtPath(
	fields: Record<string, string>,
	...paths: string[]
): string | undefined {
	return fieldMessage(fields, ...paths);
}

export async function handleSubmitFailure(
	failure: SubmitError,
	handlers: {
		onConflict: () => Promise<void>;
		onFields: (fields: Record<string, string>, message?: string) => void;
		onMessage: (message: string) => void;
	},
): Promise<void> {
	if (failure.kind === "conflict") {
		await handlers.onConflict();
		return;
	}
	if (failure.kind === "fields") {
		handlers.onFields(failure.fields, failure.message);
		return;
	}
	handlers.onMessage(failure.message);
}

export type CollectionRuleDraft = {
	categoryIds: string[];
	priceMin: string;
	priceMax: string;
	hashtags: string;
	hashtagMatch: "any" | "all";
	stores: readonly Choice[];
	onSale: boolean;
};

export function loadedCollectionCurrency(
	filter: { priceMin?: MoneyValue; priceMax?: MoneyValue } | undefined,
): string | undefined {
	return (
		filter?.priceMin?.currencyCode ||
		filter?.priceMax?.currencyCode ||
		undefined
	);
}

export function collectionRuleFilter(
	draft: CollectionRuleDraft,
	currency: string | undefined,
) {
	const list = (value: string) =>
		value
			.split(",")
			.map((item) => item.trim())
			.filter(Boolean);
	return create(CollectionRuleFilterSchema, {
		categoryIds: draft.categoryIds,
		priceMin: parseCollectionPrice(
			draft.priceMin,
			"collection.rule_filter.price_min",
			currency,
		),
		priceMax: parseCollectionPrice(
			draft.priceMax,
			"collection.rule_filter.price_max",
			currency,
		),
		hashtags: list(draft.hashtags),
		hashtagMatch:
			draft.hashtagMatch === "all" ? HashtagMatch.ALL : HashtagMatch.ANY,
		storeIds: draft.stores.map((store) => store.id),
		onSale: draft.onSale,
	});
}
