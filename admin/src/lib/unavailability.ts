import type { LocalizedMessage } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { StoreActionUnavailableReason } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";

export const GENERIC_UNAVAILABLE_LABEL = "目前不能操作";

interface Unavailability {
	message?: LocalizedMessage;
}

export function unavailableLabels(
	...lists: ReadonlyArray<readonly Unavailability[]>
): string[] {
	const labels: string[] = [];
	for (const list of lists) {
		for (const item of list) {
			const text = item.message?.message;
			const label = text ? text : GENERIC_UNAVAILABLE_LABEL;
			if (!labels.includes(label)) labels.push(label);
		}
	}
	return labels.length > 0 ? labels : [GENERIC_UNAVAILABLE_LABEL];
}

const NO_ENTRY: Record<StoreActionUnavailableReason, boolean> = {
	[StoreActionUnavailableReason.UNSPECIFIED]: false,
	[StoreActionUnavailableReason.KYC_NOT_SUBMITTED]: true,
	[StoreActionUnavailableReason.KYC_NOT_BUSINESS]: true,
	[StoreActionUnavailableReason.STORE_CLOSED]: false,
	[StoreActionUnavailableReason.STORE_PENDING_DELETION]: false,
	[StoreActionUnavailableReason.ACCOUNT_SUSPENDED]: false,
};

export const NO_ENTRY_REASONS: readonly StoreActionUnavailableReason[] = (
	Object.keys(NO_ENTRY) as unknown as StoreActionUnavailableReason[]
)
	.map(Number)
	.filter((reason) => NO_ENTRY[reason as StoreActionUnavailableReason]);

export function firstIsStructural(
	list: ReadonlyArray<{ reason: StoreActionUnavailableReason }>,
): boolean {
	const first = list[0];
	return first !== undefined && NO_ENTRY[first.reason] === true;
}

export function firstVisibleLabel(
	list: ReadonlyArray<{
		reason: StoreActionUnavailableReason;
		message?: LocalizedMessage;
	}>,
): string | undefined {
	if (list.length === 0 || firstIsStructural(list)) return undefined;
	return unavailableLabels(list)[0];
}
