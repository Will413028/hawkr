import type { OrderInvoice } from "./types";

export interface CorrectionEntry {
	visible: boolean;

	expectedSnapshotVersion: string;
}

export function correctionEntry(
	invoice: Pick<
		OrderInvoice,
		"canRequestCorrection" | "snapshotVersion"
	> | null,
): CorrectionEntry {
	if (!invoice) return { visible: false, expectedSnapshotVersion: "" };
	return {
		visible: invoice.canRequestCorrection === true,
		expectedSnapshotVersion: invoice.snapshotVersion,
	};
}
