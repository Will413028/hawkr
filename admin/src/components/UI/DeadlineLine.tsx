import type { Deadline } from "@hawkr/api/gen/hawkr/common/v1alpha1/deadline_pb";
import { deadlineView } from "@/lib/deadline";
import DeadlineText from "./DeadlineText";

export interface DeadlineLineProps {
	label: string;

	deadline: Deadline | undefined;
	now: Date;
}

export default function DeadlineLine({
	label,
	deadline,
	now,
}: DeadlineLineProps) {
	const view = deadlineView(deadline, now);
	if (view.dueText === undefined) return <>{label}：-</>;
	return (
		<>
			{label}：{view.dueText}（<DeadlineText display={view} />）
		</>
	);
}
