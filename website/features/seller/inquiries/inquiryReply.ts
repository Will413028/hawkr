import { goTrimmedRuneCount } from "@hawkr/api/text/server-text";
import { INQUIRY_REPLY_MAX_LENGTH } from "@/lib/seller/inquiries";

export interface ReplyDraftState {
	length: number;
	tooLong: boolean;
	canSubmit: boolean;
}

export function replyDraftState(input: {
	body: string;
	hasFailedPhoto: boolean;
	uploading: boolean;
	busy: boolean;
}): ReplyDraftState {
	const length = goTrimmedRuneCount(input.body);
	const tooLong = length > INQUIRY_REPLY_MAX_LENGTH;
	return {
		length,
		tooLong,
		canSubmit:
			length > 0 &&
			!tooLong &&
			!input.hasFailedPhoto &&
			!input.uploading &&
			!input.busy,
	};
}

export function itemErrorsByToken(
	byIndex: Record<number, string>,
	submittedTokens: readonly string[],
): Record<string, string> {
	return Object.fromEntries(
		Object.entries(byIndex).flatMap(([index, message]) => {
			const token = submittedTokens[Number(index)];
			return token === undefined ? [] : [[token, message]];
		}),
	);
}
