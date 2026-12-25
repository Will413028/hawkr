import {
	type GetMyOnboardingResponse,
	type OnboardingTask,
	OnboardingTaskId,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "../connect/seller";

type SellerClient = ReturnType<typeof sellerAppClient>;

export async function fetchMyOnboarding(
	client: () => SellerClient = sellerAppClient,
): Promise<GetMyOnboardingResponse> {
	return client().getMyOnboarding({});
}

export async function refreshMyPaymentAccount(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<void> {
	await client().refreshMyPaymentAccount({ storeId });
}

export function onboardingTaskState(
	onboarding: GetMyOnboardingResponse | null | undefined,
	id: OnboardingTaskId,
): OnboardingTaskState | undefined {
	return onboarding?.tasks.find((task) => task.id === id)?.state;
}

export function paymentAccountTask(
	onboarding: GetMyOnboardingResponse | null | undefined,
): OnboardingTask | undefined {
	return onboarding?.tasks.find(
		(task) => task.id === OnboardingTaskId.PAYMENT_ACCOUNT,
	);
}

export function paymentAccountCompleted(
	onboarding: GetMyOnboardingResponse | null | undefined,
): boolean {
	return (
		onboardingTaskState(onboarding, OnboardingTaskId.PAYMENT_ACCOUNT) ===
		OnboardingTaskState.COMPLETED
	);
}

export function platformReviewCompleted(
	onboarding: GetMyOnboardingResponse | null | undefined,
): boolean {
	return (
		onboardingTaskState(onboarding, OnboardingTaskId.PLATFORM_REVIEW) ===
		OnboardingTaskState.COMPLETED
	);
}
