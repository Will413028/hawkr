import type { HawkrAgentCapabilityIconName } from "./HawkrAgentCapabilityIcon";

export const ENTRY_HEADING = "今天想請 Hawkr 幫你完成什麼？";

export const ENTRY_SUBHEADING =
	"用一句話描述你要的品項、數量與到貨時間，Hawkr 會幫你把條件整理好，再去找可能的供應來源。";

export const ENTRY_COMPOSER_PLACEHOLDER =
	"例如：幫我找能在三週後配送到台北、供應 50 公斤台灣豬五花的廠商";

export interface AgentCapabilityChip {
	id: string;
	label: string;

	icon?: HawkrAgentCapabilityIconName;

	description?: string;

	template: string;
}

export const SLICE_A_CAPABILITY_CHIPS: readonly AgentCapabilityChip[] =
	Object.freeze([
		{
			id: "find-suppliers",
			label: "找供應商",
			icon: "find-suppliers",
			template:
				"我要找能在三週後配送到台北、供應 50 公斤台灣豬五花的廠商，預算每公斤 220 元以內。",
		},
		{
			id: "organise-requirements",
			label: "整理採購需求",
			icon: "organise-requirements",
			template:
				"我要採購水果禮盒 50 箱，希望在三週後送到桃園市，每箱預算 800 元，幫我把條件整理成完整的採購需求。",
		},
		{
			id: "compare-candidates",
			label: "比較候選",
			icon: "compare-candidates",
			template: "幫我比較幾家能供應有機蔬菜的商家，我最在意到貨穩定度和單價。",
		},
	]);
