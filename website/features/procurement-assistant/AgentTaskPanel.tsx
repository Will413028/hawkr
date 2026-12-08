"use client";

import type { ProcurementCandidateSearch } from "@/features/procurement-assistant/types";
import AgentActivityRail from "./AgentActivityRail";
import type { AgentActivityEvent } from "./activity";
import type { AgentMotionState } from "./agent-motion";
import CandidateSearchProgress, {
	SearchPollErrorAlert,
} from "./CandidateSearchProgress";
import HawkrAgentSprite from "./HawkrAgentSprite";
import type { AgentStep } from "./steps";
import type { ProcurementStage } from "./types";

interface AgentTaskPanelProps {
	stage: ProcurementStage;
	pending: boolean;
	liveSteps: AgentStep[];
	liveActivity: AgentActivityEvent[];

	searchActivity: AgentActivityEvent[];
	motion: AgentMotionState;
	candidateSet: ProcurementCandidateSearch | null;
	pollError: boolean;
	onRetryPolling: () => void;
}

export default function AgentTaskPanel({
	stage,
	pending,
	liveSteps,
	liveActivity,
	searchActivity,
	motion,
	candidateSet,
	pollError,
	onRetryPolling,
}: AgentTaskPanelProps) {
	if (stage !== "searching" && !pending) return null;

	if (stage === "searching") {
		return (
			<div className="hawkr-agent-processing" data-testid="agent-processing">
				{searchActivity.length > 0 ? (
					<>
						{pollError ? (
							<SearchPollErrorAlert onRetryPolling={onRetryPolling} />
						) : null}
						<h3 className="hawkr-agent-rail__heading">搜尋進度</h3>
						<AgentActivityRail
							steps={[]}
							activity={searchActivity}
							motion={motion}
						/>
					</>
				) : (
					<CandidateSearchProgress
						candidateSet={candidateSet}
						pollError={pollError}
						onRetryPolling={onRetryPolling}
					/>
				)}
			</div>
		);
	}

	const hasLiveRows = liveSteps.length > 0 || liveActivity.length > 0;

	return (
		<div className="hawkr-agent-processing" data-testid="agent-processing">
			{hasLiveRows ? (
				<>
					<h3 className="hawkr-agent-rail__heading">處理進度</h3>
					<AgentActivityRail
						steps={liveSteps}
						activity={liveActivity}
						motion={motion}
					/>
				</>
			) : (
				<div className="hawkr-agent-processing__waiting" aria-hidden="true">
					<HawkrAgentSprite
						state="SUBMITTING"
						className="hawkr-agent-rail__sprite"
						label=""
					/>
					<span>等待回應…</span>
				</div>
			)}
		</div>
	);
}
