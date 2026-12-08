"use client";

import * as React from "react";
import { buyerProcurementStreamClient } from "@/lib/connect/procurement";
import { type AgentActivityEvent, mergeLiveActivity } from "./activity";
import { activityFromProto } from "./proto-map";
import { watchRun } from "./watch-run";

export function useRunActivityStream({
	runId,
	enabled,
}: {
	runId: string | null;
	enabled: boolean;
}): AgentActivityEvent[] {
	const [activity, setActivity] = React.useState<AgentActivityEvent[]>([]);

	React.useEffect(() => {
		setActivity([]);
		if (!enabled || !runId) return;
		const controller = new AbortController();
		const client = buyerProcurementStreamClient();
		void watchRun({
			open: (request, signal) => client.watchRun(request, { signal }),
			runId,
			signal: controller.signal,
			onEvent: (event) => {
				if (event.event.case !== "activity") return;
				const row = activityFromProto(event.event.value);
				if (row) setActivity((rows) => mergeLiveActivity(rows, row));
			},
		});
		return () => controller.abort();
	}, [runId, enabled]);

	return activity;
}
