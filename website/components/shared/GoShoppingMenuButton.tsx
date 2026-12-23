"use client";

import { useTranslations } from "next-intl";
import { SITE_NAV_USER_MENU_FOOTER_BTN } from "@/components/shared/navUserMenu";
import Button from "@/components/ui/Button";
import { useGoShopping } from "@/lib/auth/useGoShopping";

export default function GoShoppingMenuButton({
	menuItemProps,
}: {
	menuItemProps: { role: "menuitem" };
}) {
	const t = useTranslations("roleSwitch");
	const goShopping = useGoShopping();
	if (!goShopping) return null;
	return (
		<Button
			{...menuItemProps}
			className={SITE_NAV_USER_MENU_FOOTER_BTN}
			variant="light"
			color="default"
			fullWidth
			onClick={goShopping}
		>
			{t("goShopping")}
		</Button>
	);
}
