import type { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import { commonUnit } from "@hawkr/ui-text/keys";
import type { UiText } from "@/lib/i18n/ui-text";

export function unitLabel(ut: UiText, unit: Unit | undefined): string {
	const message = unit === undefined ? undefined : commonUnit(unit);
	return message ? ut(message) : "";
}
