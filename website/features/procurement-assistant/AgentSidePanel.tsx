"use client";

import type * as React from "react";
import AppIcon from "@/components/shared/AppIcon";

interface AgentSidePanelProps {
	children?: React.ReactNode;
	onClose: () => void;
	hidden?: boolean;
}

export default function AgentSidePanel({
	children,
	onClose,
	hidden = false,
}: AgentSidePanelProps) {
	return (
		<aside
			id="hawkr-agent-side-panel"
			className="hawkr-agent-panel"
			hidden={hidden}
			aria-label="採購成果"
		>
			<header className="hawkr-agent-panel__header">
				<h2>成果</h2>
				<button
					type="button"
					className="hawkr-agent-panel__close"
					onClick={onClose}
				>
					<AppIcon name="arrow-left" size={17} aria-hidden="true" />
					回到對話
				</button>
			</header>
			<div className="hawkr-agent-panel__content">{children}</div>
		</aside>
	);
}
