import type { OnboardingTask } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { OnboardingTaskState } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { MaterialSymbolName } from "@hawkr/icons/material-symbol";
import type { BadgeVariant } from "@/components/UI";

export type OnboardingSummaryState =
	| { state: "loading" }
	| { state: "error"; error?: unknown }
	| { state: "ready"; tasks: OnboardingTask[]; complete: boolean };

export function onboardingSummaryOf(result: {
	error: unknown;
	data: { tasks: OnboardingTask[]; complete: boolean } | undefined;
}): OnboardingSummaryState {
	if (result.error != null) return { state: "error", error: result.error };
	if (result.data === undefined) return { state: "loading" };
	if (result.data.tasks.length === 0) return { state: "error" };
	return {
		state: "ready",
		tasks: result.data.tasks,
		complete: result.data.complete,
	};
}

export type OnboardingTaskTone =
	| "success"
	| "warning"
	| "info"
	| "muted"
	| "unknown";

export type OnboardingTaskPresentation = {
	icon: MaterialSymbolName;
	tone: OnboardingTaskTone;
};

const UNKNOWN_PRESENTATION: OnboardingTaskPresentation = {
	icon: "help",
	tone: "unknown",
};

const PRESENTATION: Readonly<
	Partial<Record<OnboardingTaskState, OnboardingTaskPresentation>>
> = {
	[OnboardingTaskState.COMPLETED]: { icon: "check_circle", tone: "success" },
	[OnboardingTaskState.ACTION_REQUIRED]: { icon: "error", tone: "warning" },
	[OnboardingTaskState.IN_PROGRESS]: { icon: "schedule", tone: "info" },
	[OnboardingTaskState.LOCKED]: { icon: "lock", tone: "muted" },
	[OnboardingTaskState.UNKNOWN]: UNKNOWN_PRESENTATION,
};

export function onboardingTaskPresentation(
	state: OnboardingTaskState,
): OnboardingTaskPresentation {
	return PRESENTATION[state] ?? UNKNOWN_PRESENTATION;
}

export function onboardingBadge(
	tasks: readonly OnboardingTask[],
	complete: boolean,
): { label: string; variant: BadgeVariant } | undefined {
	if (complete) return { label: "已開通", variant: "success" };
	const anyUnknown = tasks.some(
		(task) => onboardingTaskPresentation(task.state).tone === "unknown",
	);
	return anyUnknown ? undefined : { label: "未開通", variant: "gray" };
}
