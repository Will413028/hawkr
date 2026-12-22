import type { HawkrAgentCapabilityIconName } from "./HawkrAgentCapabilityIcon";

export const ENTRY_HEADING = "今天想請 Hawkr 幫你完成什麼？";

export const ENTRY_SUBHEADING =
	"用一句話描述你要的品項、數量與到貨時間，Hawkr 會幫你把條件整理好，再去找可能的供應來源。";

export const ENTRY_COMPOSER_PLACEHOLDER_KEY = "entryComposerPlaceholder";

export interface AgentCapabilityChip {
	id: string;
	label: string;

	icon?: HawkrAgentCapabilityIconName;

	description?: string;

	templateKey:
		| "entryFindSuppliersTemplate"
		| "entryOrganiseTemplate"
		| "entryCompareTemplate";
}

export const SLICE_A_CAPABILITY_CHIPS: readonly AgentCapabilityChip[] =
	Object.freeze([
		{
			id: "find-suppliers",
			label: "找供應商",
			icon: "find-suppliers",
			templateKey: "entryFindSuppliersTemplate",
		},
		{
			id: "organise-requirements",
			label: "整理採購需求",
			icon: "organise-requirements",
			templateKey: "entryOrganiseTemplate",
		},
		{
			id: "compare-candidates",
			label: "比較候選",
			icon: "compare-candidates",
			templateKey: "entryCompareTemplate",
		},
	]);
