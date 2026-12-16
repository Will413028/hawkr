import { Code, ConnectError } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import { submitError } from "@hawkr/api/connect/submit";
import type {
	ArchivedProduct,
	ProductStatus,
	SellerProduct,
	SellerProductSummary,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { ProductRepo } from "@/lib/products/repo";
import { priceUpdateInput, type SkuPriceEdits } from "./skuPrice";

export function setShelfStatus(
	repo: ProductRepo,
	product: SellerProductSummary,
	target: ProductStatus,
): Promise<SellerProduct> {
	return repo.setStatus(product.id, target, product.etag);
}

export function unpublishProducts(
	repo: ProductRepo,
	products: readonly SellerProductSummary[],
): Promise<ArchivedProduct[]> {
	return repo.batchArchive(
		products.map((p) => ({ productId: p.id, etag: p.etag })),
	);
}

export function deleteProduct(
	repo: ProductRepo,
	product: SellerProductSummary,
): Promise<void> {
	return repo.remove(product.id, product.etag);
}

export function saveSkuPrices(
	repo: ProductRepo,
	fetched: SellerProduct,
	edits: SkuPriceEdits,
): Promise<SellerProduct> {
	return repo.update(
		fetched.id,
		fetched.etag,
		priceUpdateInput(fetched, edits),
	);
}

export type ActionFailure =
	| { kind: "conflict" }
	| { kind: "message"; message: string };

export function actionFailure(
	err: unknown,
	defaults: DefaultErrorText,
): ActionFailure {
	const failure = submitError(err, defaults);
	if (failure.kind === "conflict") return { kind: "conflict" };
	if (failure.kind === "fields") {
		return {
			kind: "message",
			message: failure.message ?? Object.values(failure.fields)[0] ?? "",
		};
	}
	return failure;
}

export function batchFailure(
	err: unknown,
	defaults: DefaultErrorText,
): ActionFailure {
	const code = ConnectError.from(err).code;
	if (code === Code.Aborted || code === Code.FailedPrecondition) {
		return { kind: "conflict" };
	}
	return actionFailure(err, defaults);
}
