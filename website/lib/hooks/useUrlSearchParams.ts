"use client";

import * as React from "react";
import { LOCATION_CHANGE_EVENT } from "@/lib/navigation/location-change";

export function useUrlSearchParams(): URLSearchParams {
	const [search, setSearch] = React.useState("");

	React.useEffect(() => {
		const sync = () => setSearch(window.location.search);
		sync();
		window.addEventListener("popstate", sync);
		window.addEventListener(LOCATION_CHANGE_EVENT, sync);
		return () => {
			window.removeEventListener("popstate", sync);
			window.removeEventListener(LOCATION_CHANGE_EVENT, sync);
		};
	}, []);

	return React.useMemo(() => new URLSearchParams(search), [search]);
}
