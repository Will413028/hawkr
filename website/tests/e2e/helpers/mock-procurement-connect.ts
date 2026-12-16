import type { Page, Route } from "@playwright/test";
import {
	connectRequestMessage,
	errorInfoDetail,
	fulfillConnect,
	fulfillConnectError,
	localizedMessageDetail,
} from "./mock-gateway";

const SERVICE = "hawkr.procurement.v1alpha1.BuyerProcurementAppService";

function procurementMethod(method: string): RegExp {
	return new RegExp(`/api/connect/${SERVICE}/${method}(?:\\?|$)`);
}

function connectEnvelope(flags: number, json: unknown): Buffer {
	const payload = Buffer.from(JSON.stringify(json));
	const frame = Buffer.alloc(5 + payload.length);
	frame.writeUInt8(flags, 0);
	frame.writeUInt32BE(payload.length, 1);
	payload.copy(frame, 5);
	return frame;
}

type WatchFrame = Record<string, unknown>;

function fulfillWatchRun(
	route: Route,
	frames: readonly WatchFrame[],
): Promise<void> {
	return route.fulfill({
		status: 200,
		contentType: "application/connect+json",
		body: Buffer.concat([
			...frames.map((frame) => connectEnvelope(0x00, frame)),
			connectEnvelope(0x02, {}),
		]),
	});
}

function watchRunRequest(route: Route): {
	runId: string;
	cursor?: string;
} {
	const body = route.request().postDataBuffer();
	if (!body || body.length < 5) return { runId: "" };
	return JSON.parse(body.subarray(5).toString("utf8"));
}

export const watchFrame = {
	accepted(cursor: string, runId: string, conversationId: string): WatchFrame {
		return { cursor, runAccepted: { runId, conversationId } };
	},
	step(
		cursor: string,
		seq: number,
		code: string,
		status: "RUNNING" | "SUCCEEDED",
		text = "",
	): WatchFrame {
		return {
			cursor,
			step: { seq, step: { code, status: `STEP_STATUS_${status}`, text } },
		};
	},
	activity(
		cursor: string,
		row: {
			rowId: string;
			code: string;
			label: string;
			status: "PENDING" | "RUNNING" | "SUCCEEDED";
			parentRowId?: string;
			count?: number;
		},
	): WatchFrame {
		return {
			cursor,
			activity: {
				rowId: row.rowId,
				attempt: 1,
				maxAttempts: 1,
				code: row.code,
				label: row.label,
				text: "",
				status: `STEP_STATUS_${row.status}`,
				...(row.parentRowId ? { parentRowId: row.parentRowId } : {}),
				...(row.count === undefined ? {} : { count: row.count }),
			},
		};
	},
	turnResult(cursor: string, result: Record<string, unknown>): WatchFrame {
		return { cursor, turnResult: result };
	},
	finished(
		cursor: string,
		status: "SUCCEEDED" | "FAILED" | "CANCELLED" = "SUCCEEDED",
		failureReason?: string,
	): WatchFrame {
		return {
			cursor,
			finished: {
				status: `RUN_STATUS_${status}`,
				...(failureReason
					? { failureReason: `RUN_FAILURE_REASON_${failureReason}` }
					: {}),
			},
		};
	},
};

export class ConnectFailure extends Error {
	constructor(
		readonly code: Parameters<typeof fulfillConnectError>[1],
		message: string,
		readonly reason?: string,
	) {
		super(message);
	}
}

export async function mockProcurementUnary(
	page: Page,
	method: string,
	handler: (request: Record<string, unknown>) => unknown,
): Promise<void> {
	await page.route(procurementMethod(method), (route) => {
		try {
			void fulfillConnect(route, handler(connectRequestMessage(route)));
		} catch (error) {
			if (!(error instanceof ConnectFailure)) throw error;
			void fulfillConnectError(route, error.code, error.message, undefined, [
				...(error.reason ? [errorInfoDetail(error.reason)] : []),
				localizedMessageDetail(error.message),
			]);
		}
	});
}

export async function mockWatchRun(
	page: Page,
	handler: (request: {
		runId: string;
		cursor?: string;
	}) => readonly WatchFrame[],
): Promise<void> {
	await page.route(procurementMethod("WatchRun"), (route) => {
		void fulfillWatchRun(route, handler(watchRunRequest(route)));
	});
}

export function turnResultJson(
	ids: { requestId: string; conversationId: string; revisionId: string },
	extra: Record<string, unknown> = {},
) {
	return {
		...ids,
		reply: "好的，請問數量？",
		missingRequired: [],
		recordedThisTurn: [],
		...extra,
	};
}

export const ABORT_REQUEST = Symbol("abort-request");

export async function mockProcurementUnaryAbortable(
	page: Page,
	method: string,
	handler: (request: Record<string, unknown>) => unknown | typeof ABORT_REQUEST,
): Promise<void> {
	await page.route(procurementMethod(method), (route) => {
		try {
			const out = handler(connectRequestMessage(route));
			if (out === ABORT_REQUEST) {
				void route.abort("failed");
				return;
			}
			void fulfillConnect(route, out);
		} catch (error) {
			if (!(error instanceof ConnectFailure)) throw error;
			void fulfillConnectError(route, error.code, error.message, undefined, [
				...(error.reason ? [errorInfoDetail(error.reason)] : []),
				localizedMessageDetail(error.message),
			]);
		}
	});
}
