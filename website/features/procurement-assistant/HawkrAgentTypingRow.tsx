"use client";

import type { AgentMotionState } from "./agent-motion";
import HawkrAgentSprite from "./HawkrAgentSprite";

interface HawkrAgentTypingRowProps {
	label?: string;

	motion: AgentMotionState;

	ariaLabel: string;
}

export default function HawkrAgentTypingRow({
	label,
	motion,
	ariaLabel,
}: HawkrAgentTypingRowProps) {
	return (
		<li className="hawkr-agent-typing-row" aria-label={ariaLabel}>
			<HawkrAgentSprite
				state={motion}
				className="hawkr-agent-rail__sprite"
				label=""
			/>
			{label ? (
				<span className="hawkr-agent-typing-row__label">{label}</span>
			) : (
				<div className="thread-page__typing" aria-hidden="true">
					<span /> <span /> <span />
				</div>
			)}
		</li>
	);
}
