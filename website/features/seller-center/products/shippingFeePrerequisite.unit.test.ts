import { create } from "@bufbuild/protobuf";
import {
	GetMyOnboardingResponseSchema,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskSchema,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import { shippingFeePrerequisite } from "./shippingFeePrerequisite";

function onboardingWith(state: OnboardingTaskState) {
	return create(GetMyOnboardingResponseSchema, {
		tasks: [
			create(OnboardingTaskSchema, {
				id: OnboardingTaskId.PROFILE,
				state: OnboardingTaskState.ACTION_REQUIRED,
			}),
			create(OnboardingTaskSchema, {
				id: OnboardingTaskId.SHIPPING_FEE,
				state,
				action: OnboardingAction.EDIT_SHIPPING_FEE,
			}),
		],
	});
}

describe("shippingFeePrerequisite", () => {
	it("returns the shipping fee task while the store has not configured it", () => {
		expect(
			shippingFeePrerequisite(
				onboardingWith(OnboardingTaskState.ACTION_REQUIRED),
			)?.id,
		).toBe(OnboardingTaskId.SHIPPING_FEE);
	});

	it("hides the notice once configured, unknown, or not loaded", () => {
		expect(
			shippingFeePrerequisite(onboardingWith(OnboardingTaskState.COMPLETED)),
		).toBeUndefined();
		expect(
			shippingFeePrerequisite(onboardingWith(OnboardingTaskState.UNKNOWN)),
		).toBeUndefined();
		expect(shippingFeePrerequisite(null)).toBeUndefined();
	});
});
