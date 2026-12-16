import type { ProcurementCandidate } from "@/features/procurement-assistant/types";

export interface CandidateSellerGroup {
	storeId: string;

	sellerName: string;

	storeCode: string | null;
	logoUrl: string | null;

	candidates: ProcurementCandidate[];

	matchedFacts: ProcurementCandidate["matchedFacts"];
	unverifiableFacts: ProcurementCandidate["unverifiableFacts"];

	factsAsOf: string;
}

export interface GroupedPlatformCandidates {
	groups: CandidateSellerGroup[];

	ungrouped: ProcurementCandidate[];
}

export function canGroupBySeller(
	candidates: readonly ProcurementCandidate[],
): boolean {
	return candidates.some((candidate) => Boolean(candidate.storeId));
}

export function groupPlatformCandidates(
	candidates: readonly ProcurementCandidate[],
): GroupedPlatformCandidates {
	const byStore = new Map<string, CandidateSellerGroup>();
	const ungrouped: ProcurementCandidate[] = [];

	for (const candidate of candidates) {
		const storeId = candidate.storeId;
		if (!storeId) {
			ungrouped.push(candidate);
			continue;
		}

		const existing = byStore.get(storeId);
		if (!existing) {
			byStore.set(storeId, {
				storeId,
				sellerName: candidate.displayName,
				storeCode: candidate.storeCode || null,
				logoUrl: candidate.logoUrl || null,
				candidates: [candidate],
				matchedFacts: [...candidate.matchedFacts],
				unverifiableFacts: [...candidate.unverifiableFacts],
				factsAsOf: candidate.factsAsOf,
			});
			continue;
		}

		existing.candidates.push(candidate);
		mergeByKey(existing.matchedFacts, candidate.matchedFacts);
		mergeByKey(existing.unverifiableFacts, candidate.unverifiableFacts);
		if (candidate.factsAsOf > existing.factsAsOf) {
			existing.factsAsOf = candidate.factsAsOf;
		}
	}

	return { groups: [...byStore.values()], ungrouped };
}

function mergeByKey<T extends { key: string }>(
	target: T[],
	incoming: readonly T[],
): void {
	for (const item of incoming) {
		if (target.some((existing) => existing.key === item.key)) continue;
		target.push(item);
	}
}

export type SellerSelectionState = "none" | "partial" | "all";

export function sellerSelectionState(
	group: CandidateSellerGroup,
): SellerSelectionState {
	const selected = group.candidates.filter((c) => c.selected).length;
	if (selected === 0) return "none";
	return selected === group.candidates.length ? "all" : "partial";
}

export function candidatesToToggleForSeller(group: CandidateSellerGroup): {
	candidates: ProcurementCandidate[];
	nextSelected: boolean;
} {
	const nextSelected = sellerSelectionState(group) !== "all";
	return {
		candidates: group.candidates.filter((c) => c.selected !== nextSelected),
		nextSelected,
	};
}

export function countSelectedRecipients(
	candidates: readonly ProcurementCandidate[],
): number {
	const stores = new Set<string>();
	let standalone = 0;
	for (const candidate of candidates) {
		if (candidate.storeId) stores.add(candidate.storeId);
		else standalone += 1;
	}
	return stores.size + standalone;
}
