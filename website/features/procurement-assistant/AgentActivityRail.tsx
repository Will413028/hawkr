"use client";

import AppIcon from "@/components/shared/AppIcon";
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
) {
	const running = event.status === "RUNNING";
	return (
		<div
			className="hawkr-agent-rail__row"
			data-status={event.status}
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
				{activityStatusLabel(event.status)}
			</em>

			{event.count !== undefined ? (
				<span className="hawkr-agent-rail__count">
					{running ? `已整理 ${event.count} 家` : `${event.count} 家`}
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
								{renderActivityRow(row, motion)}

								{row.children.length > 0 ? (
									<ol className="hawkr-agent-rail__children">
										{row.children.map((child) => (
											<li key={child.rowId} className="hawkr-agent-rail__group">
												{renderActivityRow(child, motion)}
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
