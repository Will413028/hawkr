import {
	type GetMyOnboardingResponse,
	type OnboardingTask,
	OnboardingTaskId,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

export function shippingFeePrerequisite(
	onboarding: GetMyOnboardingResponse | null | undefined,
): OnboardingTask | undefined {
	const task = onboarding?.tasks.find(
		(t) => t.id === OnboardingTaskId.SHIPPING_FEE,
	);
	return task?.state === OnboardingTaskState.ACTION_REQUIRED ? task : undefined;
}
