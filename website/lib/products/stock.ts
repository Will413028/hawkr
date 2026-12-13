import { createClient, type Transport } from "@connectrpc/connect";
import {
	SellerCatalogAppService,
	type Sku,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";

export interface StockRepo {
	set(params: {
		skuId: string;
		quantity: number;
		expectedQuantity: number;
		requestId: string;
	}): Promise<Sku>;
	adjust(params: {
		skuId: string;
		delta: number;
		requestId: string;
	}): Promise<Sku>;
}

function requireSku(sku: Sku | undefined): Sku {
	if (!sku) throw new Error("catalog response carried no sku");
	return sku;
}

export function createStockRepo(transport: Transport): StockRepo {
	const client = createClient(SellerCatalogAppService, transport);
	return {
		async set({ skuId, quantity, expectedQuantity, requestId }) {
			const res = await client.setStock({
				skuId,
				quantity,
				expectedQuantity,
				requestId,
			});
			return requireSku(res.sku);
		},

		async adjust({ skuId, delta, requestId }) {
			const res = await client.adjustStock({ skuId, delta, requestId });
			return requireSku(res.sku);
		},
	};
}
