export const WEB_AGENT_FLAGS = [
	"WEB_PROCUREMENT_AGENT_RUNTIME_V1",

	"WEB_PROCUREMENT_AGENT_UI_V1",

	"WEB_PROCUREMENT_RFQ_PRICE_RANGE_V1",

	"WEB_PROCUREMENT_RFQ_APPROVAL_V1",
] as const;

export type WebAgentFlag = (typeof WEB_AGENT_FLAGS)[number];

export type AgentCapabilities = Readonly<Record<WebAgentFlag, boolean>>;

export const AGENT_CAPABILITIES_OFF: AgentCapabilities = Object.freeze(
	Object.fromEntries(WEB_AGENT_FLAGS.map((flag) => [flag, false])),
) as AgentCapabilities;

export function isFlagEnabled(raw: string | undefined | null): boolean {
	return raw?.trim() === "true";
}

export function parseAgentCapabilities(
	source: Partial<Record<string, string | boolean | undefined>> = {},
): AgentCapabilities {
	return Object.freeze(
		Object.fromEntries(
			WEB_AGENT_FLAGS.map((flag) => {
				const raw = source[flag];
				return [
					flag,
					typeof raw === "boolean" ? raw : isFlagEnabled(raw ?? undefined),
				];
			}),
		),
	) as AgentCapabilities;
}
