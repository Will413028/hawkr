"use client";

import { QueryClientContext } from "@tanstack/react-query";
import * as React from "react";
import { setSellerFollow } from "./repo";

export function useFollowAsBuyer(): (
	sellerId: number | string,
) => Promise<boolean> {
	const queryClient = React.useContext(QueryClientContext);
	return React.useCallback(
		async (sellerId) => {
			const followed = await setSellerFollow(sellerId, true);
			await queryClient?.invalidateQueries({ queryKey: ["buyer"] });
			return followed;
		},
		[queryClient],
	);
}
