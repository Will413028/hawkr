"use client";

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { isResultUnknown } from "@/lib/connect/result-unknown";
import { emptyAttempt, requestIdFor } from "@/lib/orders/request-id";
import { useSellerDataScope } from "@/lib/seller-data/scope";

interface Entry {
	attempt: ReturnType<typeof emptyAttempt>;
	pending: boolean;
	unread: boolean;
	listeners: Set<() => void>;
	version: number;
}

const ledgers = new WeakMap<QueryClient, Map<string, Entry>>();

function entryFor(client: QueryClient, key: string): Entry {
	let entries = ledgers.get(client);
	if (!entries) {
		entries = new Map();
		ledgers.set(client, entries);
	}
	let entry = entries.get(key);
	if (!entry) {
		entry = {
			attempt: emptyAttempt(),
			pending: false,
			unread: false,
			listeners: new Set(),
			version: 0,
		};
		entries.set(key, entry);
	}
	return entry;
}

function update(entry: Entry, next: Partial<Entry>) {
	Object.assign(entry, next, { version: entry.version + 1 });
	for (const listener of entry.listeners) listener();
}

export function useRefundLedger(orderNo: string) {
	const client = useQueryClient();
	const scope = useSellerDataScope();
	const queryKey = scope.keys.order(orderNo, { view: "detail" });
	const entry = entryFor(client, JSON.stringify(scope.keys.order(orderNo)));
	const subscribe = React.useCallback(
		(listener: () => void) => {
			entry.listeners.add(listener);
			return () => {
				entry.listeners.delete(listener);
			};
		},
		[entry],
	);
	React.useSyncExternalStore(
		subscribe,
		() => entry.version,
		() => entry.version,
	);

	const reread = async () => {
		try {
			await client.refetchQueries(
				{ queryKey, exact: true },
				{ throwOnError: true },
			);
		} catch {
			return false;
		}
		update(entry, { unread: false });
		return true;
	};

	return {
		blocked: entry.pending || entry.unread,
		unread: entry.unread,
		reread,
		send: async (
			content: unknown,
			call: (requestId: string) => Promise<unknown>,
		) => {
			if (entry.pending || entry.unread) return false;
			const requestId = requestIdFor(entry.attempt, content);
			update(entry, { pending: true });
			try {
				await call(requestId);
			} catch (error) {
				const unknown = isResultUnknown(error);
				update(entry, { pending: false, unread: unknown });
				if (unknown) await reread();
				return false;
			}
			update(entry, { pending: false, attempt: emptyAttempt() });
			return true;
		},
	};
}

export type RefundLedger = ReturnType<typeof useRefundLedger>;
