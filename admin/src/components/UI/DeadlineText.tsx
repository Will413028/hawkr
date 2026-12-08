import type { DeadlineDisplay } from "@/lib/deadline";
import "./SlaCountdown.css";

export interface DeadlineTextProps {
	display: DeadlineDisplay;

	title?: string;
}

export default function DeadlineText({ display, title }: DeadlineTextProps) {
	const tone = display.tone ? ` adm-sla--${display.tone}` : "";
	return (
		<span className={`adm-sla${tone}`} title={title}>
			{display.text}
		</span>
	);
}
