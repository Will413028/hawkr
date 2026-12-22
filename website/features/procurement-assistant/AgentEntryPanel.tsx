"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import BrandLogo from "@/components/shared/BrandLogo";
import {
	type AgentCapabilityChip,
	ENTRY_HEADING,
	ENTRY_SUBHEADING,
	SLICE_A_CAPABILITY_CHIPS,
} from "./entry-content";
import HawkrAgentCapabilityIcon from "./HawkrAgentCapabilityIcon";

interface PrefillTarget {
	id: string;
	text: string;
}

function usePrefill(
	draft: string,
	onPrefill: (text: string) => void,
): {
	pendingId: string | null;
	apply: (target: PrefillTarget) => void;
} {
	const lastAppliedRef = React.useRef<string | null>(null);
	const [pending, setPending] = React.useState<{
		id: string;
		draftAtPrompt: string;
	} | null>(null);
	const pendingId = pending?.draftAtPrompt === draft ? pending.id : null;

	const apply = (target: PrefillTarget) => {
		const untouched = draft.trim() === "" || draft === lastAppliedRef.current;
		if (!untouched && pendingId !== target.id) {
			setPending({ id: target.id, draftAtPrompt: draft });
			return;
		}
		lastAppliedRef.current = target.text;
		setPending(null);
		onPrefill(target.text);
	};

	return { pendingId, apply };
}

interface AgentEntryPanelProps {
	draft: string;

	onPrefill: (text: string) => void;

	composer: React.ReactNode;
}

interface CapabilityButtonProps {
	chip: AgentCapabilityChip;
	pending: boolean;
	onApply: (chip: AgentCapabilityChip) => void;
}

export function CapabilityButton({
	chip,
	pending,
	onApply,
}: CapabilityButtonProps) {
	const descriptionId = chip.description
		? `hawkr-agent-capability-${chip.id}-description`
		: undefined;
	const accessibleName = pending
		? `再按一次，以「${chip.label}」取代目前輸入`
		: chip.label;

	return (
		<li>
			<button
				type="button"
				className="hawkr-agent-entry__chip"
				aria-label={accessibleName}
				aria-describedby={descriptionId}
				data-capability-id={chip.id}
				data-has-icon={chip.icon ? "true" : undefined}
				data-confirm={pending ? "replace" : undefined}
				onClick={() => onApply(chip)}
			>
				{chip.icon ? <HawkrAgentCapabilityIcon icon={chip.icon} /> : null}
				<span className="hawkr-agent-entry__chip-label">
					{pending ? "再按一次取代目前輸入" : chip.label}
				</span>
				{chip.description ? (
					<span
						id={descriptionId}
						className="hawkr-agent-entry__chip-description"
					>
						{chip.description}
					</span>
				) : null}
			</button>
		</li>
	);
}

export default function AgentEntryPanel({
	draft,
	onPrefill,
	composer,
}: AgentEntryPanelProps) {
	const { pendingId, apply } = usePrefill(draft, onPrefill);

	const t = useTranslations("procurementAssistant");
	const chips: readonly AgentCapabilityChip[] = SLICE_A_CAPABILITY_CHIPS;

	return (
		<section
			className="hawkr-agent-entry"
			aria-labelledby="hawkr-agent-entry-heading"
			data-assistant-mode="live"
			data-assistant-view="entry"
		>
			<div className="hawkr-agent-entry__hero">
				<span
					className="hawkr-agent-entry__sprite hawkr-agent-sprite"
					aria-hidden="true"
				>
					<BrandLogo variant="mark" size="fill" />
				</span>
				<h1 id="hawkr-agent-entry-heading">{ENTRY_HEADING}</h1>
				<p className="hawkr-agent-entry__lede">{ENTRY_SUBHEADING}</p>
			</div>

			<ul className="hawkr-agent-entry__chips">
				{chips.map((chip) => (
					<CapabilityButton
						key={chip.id}
						chip={chip}
						pending={pendingId === chip.id}
						onApply={(target) =>
							apply({ id: target.id, text: t(target.templateKey) })
						}
					/>
				))}
			</ul>

			<div className="hawkr-agent-entry__composer">{composer}</div>
		</section>
	);
}
