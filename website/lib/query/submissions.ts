"use client";

import {
	type MutationKey,
	useMutationState,
	useQueryClient,
} from "@tanstack/react-query";
import * as React from "react";

export interface Submission<V, D> {
	variables: V;
	data: D | undefined;

	submittedAt: number;
}

export function useSubmissions<V, D>(
	mutationKey: MutationKey,
): Submission<V, D>[] {
	const states = useMutationState({
		filters: {
			mutationKey,
			predicate: (mutation) =>
				mutation.state.status === "pending" ||
				mutation.state.status === "success",
		},
		select: (mutation) => mutation.state,
	});
	return React.useMemo(
		() =>
			states.map((state) => ({
				variables: state.variables as V,
				data: state.data as D | undefined,
				submittedAt: state.submittedAt,
			})),
		[states],
	);
}

export interface SubmittedItem<T> {
	key: string;
	item: T;
}

interface SubmittableItem {
	id: string;
	optimistic?: boolean;
}

export function useSubmittedItems<
	V extends { requestId: string },
	T extends SubmittableItem,
>(options: {
	mutationKey: MutationKey;
	loaded: readonly T[];
	accepts?: (v: V) => boolean;
	build: (v: V, createdAt: number) => T;

	landed?: (data: T, v: V) => T;
}): SubmittedItem<T>[] {
	const { mutationKey, loaded, accepts, build, landed } = options;
	const queryClient = useQueryClient();
	const submissions = useSubmissions<V, T>(mutationKey);

	const landedIds = React.useMemo(() => {
		const loadedIds = new Set(loaded.map((c) => c.id));
		return submissions
			.filter((s) => s.data && loadedIds.has(s.data.id))
			.map((s) => s.variables.requestId);
	}, [submissions, loaded]);

	React.useEffect(() => {
		if (landedIds.length === 0) return;
		const cache = queryClient.getMutationCache();
		for (const mutation of cache.findAll({
			mutationKey,
			predicate: (m) =>
				m.state.status === "success" &&
				landedIds.includes((m.state.variables as V).requestId),
		})) {
			cache.remove(mutation);
		}
	}, [landedIds, mutationKey, queryClient]);

	return React.useMemo(() => {
		const loadedIds = new Set(loaded.map((c) => c.id));
		return submissions.flatMap((s) => {
			if (accepts && !accepts(s.variables)) return [];
			const key = `tmp-${s.variables.requestId}`;
			if (loadedIds.has(key) || (s.data && loadedIds.has(s.data.id))) return [];
			const item = s.data
				? {
						...(landed ? landed(s.data, s.variables) : s.data),
						optimistic: true,
					}
				: build(s.variables, Math.floor(s.submittedAt / 1000));
			return [{ key, item }];
		});
	}, [submissions, loaded, accepts, build, landed]);
}
