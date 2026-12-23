"use client";

import * as React from "react";
import { usePathname } from "@/lib/intl/navigation";
import { isDelegatedWorkspacePath } from "@/lib/navigation/delegated-workspace";
import { commitDocumentNavigation } from "@/lib/navigation/document-location";
import { useAuth } from "./context";

export function useGoShopping(): (() => void) | null {
	const { switchRole } = useAuth();
	const pathname = usePathname() ?? "";
	const goShopping = React.useCallback(() => {
		if (switchRole("buyer")) commitDocumentNavigation("/");
	}, [switchRole]);

	return isDelegatedWorkspacePath(pathname) ? null : goShopping;
}
