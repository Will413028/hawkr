import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfoSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	type Sku,
	SkuSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { describe, expect, it, vi } from "vitest";
import {
	adjustStock,
	createStockRequestIds,
	parseStockInput,
	type StockDeps,
	setStock,
} from "./stockActions";

function conflict(metadata: Record<string, string>): ConnectError {
	return new ConnectError("conflict", Code.Aborted, undefined, [
		{
			desc: ErrorInfoSchema,
			value: create(ErrorInfoSchema, {
				reason: "VERSION_CONFLICT",
				domain: "hawkr",
				metadata,
			}),
		},
	]);
}

const sku = (id: string, stockQty: number): Sku =>
	create(SkuSchema, { id, stockQty });

function deps(overrides: Partial<StockDeps> = {}) {
	let n = 0;
	const stock = {
		set: vi.fn(
			async (p: { skuId: string; quantity: number; requestId: string }) =>
				sku(p.skuId, p.quantity),
		),
		adjust: vi.fn(
			async (p: { skuId: string; delta: number; requestId: string }) =>
				sku(p.skuId, 10 + p.delta),
		),
	};
	const value: StockDeps = {
		stock,
		defaults: () => "default text",
		requestIds: createStockRequestIds(() => `id-${++n}`),
		...overrides,
	};
	return { value, stock };
}

describe("setStock", () => {
	it("sends the displayed value as expected_quantity", async () => {
		const d = deps();
		const result = await setStock(d.value, sku("s1", 4), 9);
		expect(d.stock.set).toHaveBeenCalledWith({
			skuId: "s1",
			quantity: 9,
			expectedQuantity: 4,
			requestId: "id-1",
		});
		expect(result.kind).toBe("ok");
	});

	it("reports currentQuantity from the conflict and applies nothing", async () => {
		const d = deps();
		d.stock.set.mockRejectedValueOnce(
			conflict({ conflictTarget: "stock", currentQuantity: "7" }),
		);
		const result = await setStock(d.value, sku("s1", 4), 9);
		expect(result).toEqual({ kind: "mismatch", current: 7 });
		expect(d.stock.set).toHaveBeenCalledTimes(1);
	});

	it("does not treat a conflict on another target as a stock mismatch", async () => {
		const d = deps();
		d.stock.set.mockRejectedValueOnce(
			conflict({ conflictTarget: "product", currentQuantity: "7" }),
		);
		const result = await setStock(d.value, sku("s1", 4), 9);
		expect(result.kind).toBe("error");
	});

	it("reuses the request id after a lost response and renews it after success", async () => {
		const d = deps();
		d.stock.set.mockRejectedValueOnce(
			new ConnectError("down", Code.Unavailable),
		);
		await setStock(d.value, sku("s1", 4), 9);
		await setStock(d.value, sku("s1", 4), 9);
		await setStock(d.value, sku("s1", 4), 9);
		const ids = d.stock.set.mock.calls.map((c) => c[0].requestId);
		expect(ids).toEqual(["id-1", "id-1", "id-2"]);
	});

	it("renews the request id for a repeated increment once another write succeeded", async () => {
		const d = deps();
		d.stock.adjust.mockRejectedValueOnce(
			new ConnectError("down", Code.Unavailable),
		);
		await adjustStock(d.value, sku("s1", 10), 1);
		await setStock(d.value, sku("s1", 10), 20);
		await adjustStock(d.value, sku("s1", 20), 1);
		const ids = d.stock.adjust.mock.calls.map((c) => c[0].requestId);
		expect(ids).toEqual(["id-1", "id-3"]);
	});

	it("does not reuse the request id after the server answered with an error", async () => {
		const d = deps();
		d.stock.set.mockRejectedValueOnce(
			new ConnectError("bad", Code.InvalidArgument),
		);
		const first = await setStock(d.value, sku("s1", 4), 9);
		expect(first.kind).toBe("error");
		await setStock(d.value, sku("s1", 4), 9);
		const ids = d.stock.set.mock.calls.map((c) => c[0].requestId);
		expect(ids).toEqual(["id-1", "id-2"]);
	});
});

describe("adjustStock", () => {
	it("sends the signed delta with a request id", async () => {
		const d = deps();
		const result = await adjustStock(d.value, sku("s1", 10), -1);
		expect(d.stock.adjust).toHaveBeenCalledWith({
			skuId: "s1",
			delta: -1,
			requestId: "id-1",
		});
		expect(result.kind).toBe("ok");
	});

	it("shows the server text when the stock would go negative", async () => {
		const d = deps();
		d.stock.adjust.mockRejectedValueOnce(
			new ConnectError("below zero", Code.FailedPrecondition),
		);
		const result = await adjustStock(d.value, sku("s1", 0), -1);
		expect(result.kind).toBe("error");
	});
});

describe("parseStockInput", () => {
	it("accepts whole numbers inside the int32 range only", () => {
		expect(parseStockInput(" 12 ")).toBe(12);
		expect(parseStockInput("")).toBeNull();
		expect(parseStockInput("-1")).toBeNull();
		expect(parseStockInput("1.5")).toBeNull();
		expect(parseStockInput("2147483648")).toBeNull();
	});
});
