import { Code, ConnectError, type Transport } from "@connectrpc/connect";
import { createQueryOptions } from "@connectrpc/connect-query";
import {
	type PaymentAccount,
	PaymentAdminService,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { PaymentAccountStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { skipToken } from "@tanstack/react-query";

export type PaymentAccountState =
	| { state: "loading" }
	| { state: "error"; error?: unknown }
	| { state: "notFound" }
	| { state: "ready"; account: PaymentAccount };

export function paymentAccountCreated(account: PaymentAccount): boolean {
	return account.status !== PaymentAccountStatus.NOT_CREATED;
}

export function waitingOrdersText(account: PaymentAccount): string {
	return `${account.waitingAccountOrderCount.toString()} 張`;
}

export function canRetryPurge(account: PaymentAccount): boolean {
	if (!account.purgeBlockedTime || account.purgeReplayPending) return false;
	const unresolved = account.purgeBlockedReason.startsWith(
		"unresolved_creation",
	);
	return !(unresolved && account.createUnresolved);
}

export function canDeleteMapping(account: PaymentAccount): boolean {
	return Boolean(account.purgeBlockedTime) && !account.purgeReplayPending;
}

export function paymentAccountOf(result: {
	error: unknown;
	data: { account?: PaymentAccount } | undefined;
}): PaymentAccountState {
	if (result.error != null) {
		return result.error instanceof ConnectError &&
			result.error.code === Code.NotFound
			? { state: "notFound" }
			: { state: "error", error: result.error };
	}
	if (result.data === undefined) return { state: "loading" };
	if (!result.data.account) return { state: "error" };
	return { state: "ready", account: result.data.account };
}

export function paymentAccountQueryOptions(
	transport: Transport,
	storeId: string | undefined,
) {
	return createQueryOptions(
		PaymentAdminService.method.getPaymentAccount,
		storeId ? { storeId } : skipToken,
		{ transport },
	);
}
