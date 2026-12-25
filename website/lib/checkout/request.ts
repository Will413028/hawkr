import type {
	CheckoutStorePreview,
	PreviewCheckoutResponse,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type { MoneyValue } from "@hawkr/api/proto/money";
import { postalAddressOf } from "@/lib/addresses/postal";
import type { CartLine } from "@/lib/cart";
import type { CheckoutDraft, CheckoutRecipient } from "./draft";

export function draftLines(
	draft: CheckoutDraft,
	cartLines: readonly CartLine[],
): CartLine[] | null {
	const bySku = new Map(cartLines.map((line) => [line.skuId, line]));
	const lines: CartLine[] = [];
	for (const store of draft.stores) {
		for (const skuId of store.skuIds) {
			const line = bySku.get(skuId);
			if (!line?.price || line.unavailability) return null;
			lines.push(line);
		}
	}
	return lines;
}

function money(value: MoneyValue | undefined) {
	return value
		? {
				currencyCode: value.currencyCode,
				units: value.units,
				nanos: value.nanos,
			}
		: undefined;
}

export function destinationOf(
	recipient: Pick<
		CheckoutRecipient,
		| "regionCode"
		| "postalCode"
		| "administrativeArea"
		| "locality"
		| "addressLines"
	>,
) {
	return postalAddressOf({
		regionCode: recipient.regionCode,
		postalCode: recipient.postalCode,
		administrativeArea: recipient.administrativeArea,
		locality: recipient.locality,
		addressLine: recipient.addressLines.join(" "),
	});
}

export function previewRequest(
	draft: CheckoutDraft & { recipient: CheckoutRecipient },
	lines: readonly CartLine[],
) {
	return {
		items: lines.map((line) => ({
			skuId: line.skuId,
			quantity: line.quantity,
			expectedUnitPrice: money(line.price),
		})),
		destination: destinationOf(draft.recipient),
		storeSelections: draft.stores.map((store) => ({
			storeId: store.storeId,
			shippingOptionHandle: store.shippingOptionHandle,
		})),
		voucherId: draft.voucher?.id ?? "",
	};
}

export function confirmContent(
	draft: CheckoutDraft & { recipient: CheckoutRecipient },
	preview: PreviewCheckoutResponse,
) {
	return {
		items: preview.stores.flatMap((store) =>
			store.items.map((item) => ({
				skuId: item.skuId,
				quantity: item.quantity,
				expectedUnitPrice: money(item.unitPrice),
			})),
		),
		receiverName: draft.recipient.name,
		receiverPhone: draft.recipient.phone,
		destination: destinationOf(draft.recipient),
		storeSelections: preview.stores.map((store: CheckoutStorePreview) => ({
			storeId: store.store?.id ?? "",
			shippingOptionHandle: store.selectedShippingOptionHandle,
			expectedShippingFee: money(store.shippingFee),
			buyerNote: (draft.notes[store.store?.id ?? ""] ?? "").trim(),
		})),
		voucherId: draft.voucher?.id ?? "",
	};
}

export function fingerprintable(content: unknown): unknown {
	return JSON.parse(
		JSON.stringify(content, (_, value) =>
			typeof value === "bigint" ? value.toString() : value,
		),
	);
}
