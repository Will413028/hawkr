import type { AppIconName } from "@/components/shared/AppIcon";

export type PublicNarrativeKind =
	| "UNDERSTOOD"
	| "CONTEXT"
	| "RATIONALE"
	| "WARNING"
	| "NEXT_STEP"
	| "COMPLETE"
	| "SUMMARY";

export interface PublicNarrativeBlock {
	kind: PublicNarrativeKind;
	text: string;
}

const NARRATIVE_ICON: Readonly<Record<PublicNarrativeKind, AppIconName>> =
	Object.freeze({
		UNDERSTOOD: "message",
		CONTEXT: "clipboard",
		RATIONALE: "info",
		WARNING: "warning",
		NEXT_STEP: "arrow-right",
		COMPLETE: "check",
		SUMMARY: "message",
	});

export function narrativeIcon(kind: PublicNarrativeKind): AppIconName | null {
	return NARRATIVE_ICON[kind] ?? null;
}

export function legacyReplyToBlocks(reply: string): PublicNarrativeBlock[] {
	const text = reply.trim();
	return text ? [{ kind: "SUMMARY", text }] : [];
}
