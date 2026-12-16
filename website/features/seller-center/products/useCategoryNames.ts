"use client";

import { useQuery } from "@tanstack/react-query";
import * as React from "react";
import { type CatalogCategory, listCategories } from "@/lib/catalog/public";
import { queryKeys } from "@/lib/query/keys";

export function categoryNameIndex(
	tree: readonly CatalogCategory[],
): ReadonlyMap<string, string> {
	const index = new Map<string, string>();
	const walk = (nodes: readonly CatalogCategory[]) => {
		for (const node of nodes) {
			index.set(node.id, node.name);
			walk(node.children);
		}
	};
	walk(tree);
	return index;
}

export function useCategoryNames(): ReadonlyMap<string, string> {
	const query = useQuery({
		queryKey: queryKeys.categories.publicTree(),
		queryFn: ({ signal }) => listCategories({ signal }),
		staleTime: 5 * 60 * 1000,
	});
	return React.useMemo(() => categoryNameIndex(query.data ?? []), [query.data]);
}
