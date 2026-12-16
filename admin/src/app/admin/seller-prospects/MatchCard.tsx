"use client";

import {
	type ProspectMatch,
	ProspectMatchTier,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/prospect_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { StatusBadge } from "@/components/UI";
import { matchReasonsText, matchTierText } from "@/lib/seller-prospects";

export function matchCardStyle(isT1: boolean) {
	return {
		display: "flex",
		alignItems: "center",
		gap: 10,
		minHeight: 44,
		padding: "10px 14px",
		marginBottom: 8,
		borderRadius: 8,
		textDecoration: "none",
		color: "inherit",
		border: `1px solid var(--${isT1 ? "danger-light" : "gray-300"})`,
		background: `var(--${isT1 ? "danger-bg" : "white"})`,
	} as const;
}

export function MatchCard({ match }: { match: ProspectMatch }) {
	const isT1 = match.tier === ProspectMatchTier.T1_TAX_ID;
	const prospect = match.prospect;
	return (
		<a
			href={`/admin/seller-prospects/${prospect?.id ?? ""}`}
			target="_blank"
			rel="noopener noreferrer"
			style={matchCardStyle(isT1)}
		>
			<StatusBadge variant={isT1 ? "danger" : "warning"} size="sm">
				{matchTierText(match.tier)}
			</StatusBadge>
			<span style={{ fontSize: 13, color: "var(--gray-700)" }}>
				{matchReasonsText(match.matchedOn)}
			</span>
			<span style={{ marginLeft: "auto", fontWeight: 600 }}>
				{prospect?.displayName || "（未命名）"}
				<MaterialSymbol name="open_in_new" style={{ marginLeft: 4 }} />
			</span>
		</a>
	);
}
