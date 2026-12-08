"use client";

import * as React from "react";
import { buyerProcurementClient } from "@/lib/connect/procurement";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import type { BuyerQuoteFailure } from "./buyer-quote-contract";
import { procurementFailureFrom } from "./errors";
import {
	type RuntimeSnapshot,
	runtimeSnapshotFromProto,
} from "./runtime-snapshot-contract";
import type { PublishedRfqPublication } from "./types";

const RESPONSES_PAGE_SIZE = 100;

export type RuntimeSnapshotState =
	| { status: "idle" }
	| { status: "loading" }
	| { status: "success"; snapshot: RuntimeSnapshot }
	| { status: "error"; error: BuyerQuoteFailure };

export interface RfqDealTruthCounts {
	responseCount: number | null;
	shortlistCount: number | null;

	error: BuyerQuoteFailure | null;
}

const UNKNOWN_COUNTS: RfqDealTruthCounts = {
	responseCount: null,
	shortlistCount: null,
	error: null,
};

export interface RfqRuntimeSnapshot {
	state: RuntimeSnapshotState;

	publication: PublishedRfqPublication | null;
	counts: RfqDealTruthCounts;
	refresh: () => Promise<void>;
}

export function useRfqRuntimeSnapshot(
	conversationId: string | null,
	requestId: string | null,
): RfqRuntimeSnapshot {
	const defaults = useDefaultErrorText();
	const [state, setState] = React.useState<RuntimeSnapshotState>({
		status: "idle",
	});
	const [counts, setCounts] =
		React.useState<RfqDealTruthCounts>(UNKNOWN_COUNTS);
	const generationRef = React.useRef(0);

	const refresh = React.useCallback(async () => {
		if (!conversationId) {
			setState({ status: "idle" });
			setCounts(UNKNOWN_COUNTS);
			return;
		}
		generationRef.current += 1;
		const generation = generationRef.current;
		const isCurrent = () => generation === generationRef.current;
		setState({ status: "loading" });
		const client = buyerProcurementClient();

		let snapshot: RuntimeSnapshot;
		try {
			snapshot = runtimeSnapshotFromProto(
				await client.getRuntimeSnapshot({ conversationId }),
			);
		} catch (error) {
			if (!isCurrent()) return;
			setState({
				status: "error",
				error: procurementFailureFrom(error, defaults),
			});
			setCounts(UNKNOWN_COUNTS);
			return;
		}
		if (!isCurrent()) return;
		setState({ status: "success", snapshot });

		const publicationId = snapshot.publication?.publicationId;
		if (!requestId || !publicationId) {
			setCounts(UNKNOWN_COUNTS);
			return;
		}
		try {
			let responseCount = 0;
			let shortlistCount = 0;
			let pageToken = "";
			do {
				const res = await client.listSellerResponses({
					requestId,
					publicationId,
					pageSize: RESPONSES_PAGE_SIZE,
					pageToken,
				});
				if (!isCurrent()) return;
				responseCount += res.sellerResponses.length;
				shortlistCount += res.sellerResponses.filter(
					(r) => r.shortlisted,
				).length;
				if (res.nextPageToken !== "" && res.nextPageToken === pageToken) {
					throw new Error(
						"ListSellerResponses next_page_token did not advance",
					);
				}
				pageToken = res.nextPageToken;
			} while (pageToken !== "");
			setCounts({ responseCount, shortlistCount, error: null });
		} catch (error) {
			if (!isCurrent()) return;
			setCounts({
				responseCount: null,
				shortlistCount: null,
				error: procurementFailureFrom(error, defaults),
			});
		}
	}, [conversationId, requestId, defaults]);

	React.useEffect(() => {
		void refresh();
		return () => {
			generationRef.current += 1;
		};
	}, [refresh]);

	const publication = React.useMemo(
		() => (state.status === "success" ? state.snapshot.publication : null),
		[state],
	);

	return { state, publication, counts, refresh };
}
