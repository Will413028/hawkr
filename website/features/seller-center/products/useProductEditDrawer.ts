"use client";

import * as React from "react";

export function useProductEditDrawer() {
	const [editProductId, setEditProductId] = React.useState<string | null>(null);
	const [expanded, setExpanded] = React.useState(false);

	const openEdit = React.useCallback((productId: string) => {
		setEditProductId(productId);
		setExpanded(false);
	}, []);
	const closeEdit = React.useCallback(() => setEditProductId(null), []);
	const toggleExpanded = React.useCallback(() => setExpanded((v) => !v), []);

	return { editProductId, expanded, openEdit, closeEdit, toggleExpanded };
}
