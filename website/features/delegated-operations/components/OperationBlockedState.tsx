"use client";

import Button from "@/components/ui/Button";
import { delegatedSessionStateCopy } from "../labels";
import type { DelegatedSessionState } from "../state/session";

export default function OperationBlockedState({
	state,
	returnUrl,
	onRetryEnd,
	retryingEnd = false,
}: {
	state: DelegatedSessionState;
	returnUrl: string;
	onRetryEnd?: () => void;
	retryingEnd?: boolean;
}) {
	const copy = delegatedSessionStateCopy(state);
	const canRetryEnd = state === "end_unknown" && Boolean(onRetryEnd);
	return (
		<div className="adm-blocked">
			<div className="adm-blocked__card" role="alert">
				<h1 className="adm-blocked__title">{copy.title}</h1>
				<p className="adm-blocked__body">{copy.description}</p>
				{canRetryEnd && (
					<Button
						variant="bordered"
						className="self-center"
						isLoading={retryingEnd}
						loadingLabel="結束中…"
						onClick={onRetryEnd}
					>
						重試結束代行
					</Button>
				)}

				<a data-hkui-button="" className="adm-blocked__link" href={returnUrl}>
					← 返回 ADM
				</a>
			</div>
		</div>
	);
}
