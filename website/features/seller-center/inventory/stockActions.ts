import { Code, ConnectError } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import { factsFromError, isNoResponse } from "@hawkr/api/connect/errors";
import type { Sku } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import type { StockRepo } from "@/lib/products/stock";
import { actionFailure } from "../products/productActions";

export const STOCK_MAX = 2147483647;

const WHOLE_NUMBER = /^\d+$/;

export type StockResult =
	| { kind: "ok"; sku: Sku }
	| { kind: "mismatch"; current: number }
	| { kind: "error"; message: string };

export interface StockDeps {
	stock: StockRepo;
	defaults: DefaultErrorText;
	requestIds: StockRequestIds;
}

export interface StockRequestIds {
	take(skuId: string, key: string): string;
	settle(skuId: string, key: string): void;
	settleSku(skuId: string): void;
	clear(): void;
}

export function createStockRequestIds(
	newId: () => string = () => crypto.randomUUID(),
): StockRequestIds {
	const pending = new Map<string, Map<string, string>>();
	return {
		take(skuId, key) {
			const keys = pending.get(skuId) ?? new Map<string, string>();
			pending.set(skuId, keys);
			const existing = keys.get(key);
			if (existing !== undefined) return existing;
			const id = newId();
			keys.set(key, id);
			return id;
		},
		settle(skuId, key) {
			pending.get(skuId)?.delete(key);
		},
		settleSku(skuId) {
			pending.delete(skuId);
		},
		clear() {
			pending.clear();
		},
	};
}

export function parseStockInput(raw: string): number | null {
	const trimmed = raw.trim();
	if (!WHOLE_NUMBER.test(trimmed)) return null;
	const value = Number(trimmed);
	return value <= STOCK_MAX ? value : null;
}

function resendable(err: unknown): boolean {
	if (isNoResponse(err)) return true;
	const e = ConnectError.from(err);
	if (e.code === Code.Unavailable || e.code === Code.DeadlineExceeded) {
		return true;
	}
	return (
		e.code === Code.Aborted &&
		factsFromError(e).reason === ErrorReason[ErrorReason.REQUEST_IN_PROGRESS]
	);
}

const STOCK_CONFLICT_TARGET = "stock";

export function stockMismatchCurrent(err: unknown): number | null {
	const e = ConnectError.from(err);
	if (e.code !== Code.Aborted) return null;
	const facts = factsFromError(e);
	if (
		facts.reasonDomain !== "hawkr" ||
		facts.reason !== ErrorReason[ErrorReason.VERSION_CONFLICT] ||
		facts.metadata.conflictTarget !== STOCK_CONFLICT_TARGET
	) {
		return null;
	}
	return parseStockInput(facts.metadata.currentQuantity ?? "");
}

async function run(
	deps: StockDeps,
	skuId: string,
	key: string,
	call: (requestId: string) => Promise<Sku>,
): Promise<StockResult> {
	const requestId = deps.requestIds.take(skuId, key);
	try {
		const sku = await call(requestId);
		deps.requestIds.settleSku(skuId);
		return { kind: "ok", sku };
	} catch (err) {
		if (!resendable(err)) deps.requestIds.settle(skuId, key);
		const current = stockMismatchCurrent(err);
		if (current !== null) return { kind: "mismatch", current };
		const failure = actionFailure(err, deps.defaults);
		return {
			kind: "error",
			message:
				failure.kind === "message"
					? failure.message
					: deps.defaults(Code.Aborted),
		};
	}
}

export function setStock(
	deps: StockDeps,
	sku: Pick<Sku, "id" | "stockQty">,
	quantity: number,
): Promise<StockResult> {
	const expectedQuantity = sku.stockQty;
	return run(
		deps,
		sku.id,
		`set:${sku.id}:${quantity}:${expectedQuantity}`,
		(requestId) =>
			deps.stock.set({
				skuId: sku.id,
				quantity,
				expectedQuantity,
				requestId,
			}),
	);
}

export function adjustStock(
	deps: StockDeps,
	sku: Pick<Sku, "id">,
	delta: number,
): Promise<StockResult> {
	return run(deps, sku.id, `adjust:${sku.id}:${delta}`, (requestId) =>
		deps.stock.adjust({ skuId: sku.id, delta, requestId }),
	);
}
