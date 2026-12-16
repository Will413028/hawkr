import type { GetMyOnboardingResponse } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { paymentAccountCompleted } from "./onboarding-summary";
import { isStoreCertified, type MyStore } from "./store";

export function walletShowsTransactions(
	seller: MyStore | null | undefined,
	onboarding: GetMyOnboardingResponse | null | undefined,
): boolean {
	return isStoreCertified(seller) && paymentAccountCompleted(onboarding);
}
