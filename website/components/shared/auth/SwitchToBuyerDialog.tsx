"use client";

import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { useAuth } from "@/lib/auth/context";

export default function SwitchToBuyerDialog({
	onClose,
	onConfirm,
}: {
	onClose: () => void;
	onConfirm: () => void;
}) {
	const t = useTranslations("roleSwitch");
	const { switchRole } = useAuth();
	const confirm = () => {
		if (!switchRole("buyer")) return;
		onClose();
		onConfirm();
	};

	return (
		<Dialog
			open
			onClose={onClose}
			title={t("title")}
			footer={
				<>
					<Button variant="bordered" color="default" onClick={onClose}>
						{t("cancel")}
					</Button>
					<Button onClick={confirm}>{t("confirm")}</Button>
				</>
			}
		>
			<p className="m-0 text-sm leading-relaxed">{t("description")}</p>
		</Dialog>
	);
}
