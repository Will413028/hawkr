import { create } from "@bufbuild/protobuf";
import { LocalizedMessageSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	type GetMyOnboardingResponse,
	GetMyOnboardingResponseSchema,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskSchema,
	type OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

export interface TaskFixture {
	id: OnboardingTaskId;
	state: OnboardingTaskState;
	action?: OnboardingAction;
	title?: string;
	status?: string;
}

export function onboardingFixture(
	tasks: readonly TaskFixture[],
	complete = false,
): GetMyOnboardingResponse {
	return create(GetMyOnboardingResponseSchema, {
		complete,
		tasks: tasks.map((t) =>
			create(OnboardingTaskSchema, {
				id: t.id,
				state: t.state,
				action: t.action ?? OnboardingAction.NONE,
				title: create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message: t.title ?? `伺服器標題${t.id}`,
				}),
				status: create(LocalizedMessageSchema, {
					locale: "zh-TW",
					message: t.status ?? `伺服器狀態${t.id}${t.state}`,
				}),
			}),
		),
	});
}

export function requiredFixture(
	profile: Pick<TaskFixture, "state" | "action">,
	platformReview: Pick<TaskFixture, "state" | "action">,
	paymentAccount: Pick<TaskFixture, "state" | "action">,
	complete = false,
): GetMyOnboardingResponse {
	return onboardingFixture(
		[
			{ id: OnboardingTaskId.PROFILE, ...profile },
			{ id: OnboardingTaskId.PLATFORM_REVIEW, ...platformReview },
			{ id: OnboardingTaskId.PAYMENT_ACCOUNT, ...paymentAccount },
		],
		complete,
	);
}
