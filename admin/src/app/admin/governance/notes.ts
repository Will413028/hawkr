import type { SeverityChange } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";

export function severityChangeText(
	change: Pick<SeverityChange, "fromSeverity" | "toSeverity">,
): string {
	return `改嚴重度：${violationSeverityText(change.fromSeverity)} → ${violationSeverityText(change.toSeverity)}`;
}
