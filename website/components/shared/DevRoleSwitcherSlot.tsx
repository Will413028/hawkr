"use client";

import dynamic from "next/dynamic";

const RoleSwitcher = dynamic(() => import("@/components/shared/RoleSwitcher"), {
	loading: () => null,
});

export default function DevRoleSwitcherSlot() {
	return <RoleSwitcher />;
}
