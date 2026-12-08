import "server-only";

import {
	type AgentCapabilities,
	parseAgentCapabilities,
	WEB_AGENT_FLAGS,
} from "./capabilities";

export function readAgentCapabilities(): AgentCapabilities {
	return parseAgentCapabilities(
		Object.fromEntries(
			WEB_AGENT_FLAGS.map((flag) => [flag, process.env[flag]]),
		),
	);
}
