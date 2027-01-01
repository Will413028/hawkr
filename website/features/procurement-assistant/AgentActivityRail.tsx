"use client";

import { StepStatus } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { procurementActivitySellerCount } from "@hawkr/ui-text/keys";
import AppIcon from "@/components/shared/AppIcon";
import { type UiText, useUiText } from "@/lib/i18n/ui-text";
import {
	type AgentActivityEvent,
	activityLabel,
	activityStatusLabel,
	groupActivityRows,
} from "./activity";
import type { AgentMotionState } from "./agent-motion";
import HawkrAgentSprite from "./HawkrAgentSprite";
import { type AgentStep, stepIcon, stepLabel } from "./steps";

interface AgentActivityRailProps {
	steps: AgentStep[];

	activity?: AgentActivityEvent[];

	motion: AgentMotionState;
}

function renderActivityRow(
	event: AgentActivityEvent,
	motion: AgentMotionState,
	ut: UiText,
) {
	const running = event.status === StepStatus.RUNNING;
	return (
		<div
			className="hawkr-agent-rail__row"
			data-status={StepStatus[event.status]}
			data-row-id={event.rowId}
		>
			{running ? (
				<HawkrAgentSprite
					state={motion}
					className="hawkr-agent-rail__row-sprite"
					label=""
				/>
			) : (
				<AppIcon name={stepIcon(event.code)} size={16} aria-hidden="true" />
			)}
			<span className="hawkr-agent-rail__copy">{activityLabel(event)}</span>

			<em className="hawkr-agent-rail__state">
				{activityStatusLabel(ut, event.status)}
			</em>

			{event.count !== undefined ? (
				<span className="hawkr-agent-rail__count">
					{ut(
						procurementActivitySellerCount({
							status: event.status,
							count: Number(event.count),
						}),
					)}
				</span>
			) : null}
		</div>
	);
}

export default function AgentActivityRail({
	steps,
	activity,
	motion,
}: AgentActivityRailProps) {
	const ut = useUiText();
	const showActivity = activity !== undefined && activity.length > 0;

	return (
		<div
			className="hawkr-agent-rail"
			aria-hidden="true"
			data-testid="agent-activity-rail"
		>
			<ol className="hawkr-agent-rail__list">
				{showActivity
					? groupActivityRows(activity).map((row) => (
							<li key={row.rowId} className="hawkr-agent-rail__group">
								{renderActivityRow(row, motion, ut)}

								{row.children.length > 0 ? (
									<ol className="hawkr-agent-rail__children">
										{row.children.map((child) => (
											<li key={child.rowId} className="hawkr-agent-rail__group">
												{renderActivityRow(child, motion, ut)}
											</li>
										))}
									</ol>
								) : null}
							</li>
						))
					: steps.map((step) => {
							const running = step.status === "RUNNING";
							return (
								<li
									key={step.code}
									className="hawkr-agent-rail__row"
									data-status={step.status}
								>
									{running ? (
										<HawkrAgentSprite
											state={motion}
											className="hawkr-agent-rail__row-sprite"
											label=""
										/>
									) : (
										<AppIcon
											name={stepIcon(step.code)}
											size={16}
											aria-hidden="true"
										/>
									)}
									<span className="hawkr-agent-rail__copy">
										{stepLabel(step)}
									</span>

									{running ? (
										<em className="hawkr-agent-rail__state">進行中</em>
									) : null}
								</li>
							);
						})}
			</ol>
		</div>
	);
}
