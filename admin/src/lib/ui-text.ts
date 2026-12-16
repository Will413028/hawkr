import type { UiMessage } from "@hawkr/ui-text/format";
import { commonUnknown } from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";

export function unknownText(): string {
	return formatStaff(commonUnknown());
}

export function staffTextOrUnknown(message: UiMessage | undefined): string {
	return message === undefined ? unknownText() : formatStaff(message);
}
