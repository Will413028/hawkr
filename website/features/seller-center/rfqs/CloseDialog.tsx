"use client";

import { useTranslations } from "next-intl";
import { Dialog } from "@/components/ui";
import Button from "@/components/ui/Button";

interface Props {
	title: string;
	body: string;
	message: string;
	pending: boolean;
	onConfirm: () => void;
	onClose: () => void;
}

export default function CloseDialog({
	title,
	body,
	message,
	pending,
	onConfirm,
	onClose,
}: Props) {
	const t = useTranslations("sellerRfqs");
	return (
		<Dialog
			open
			onClose={onClose}
			title={title}
			closeLabel={t("close")}
			isDismissable={!pending}
			className="max-sm:max-w-full"
		>
			<div className="flex flex-col gap-3 text-sm">
				<p className="m-0">{body}</p>
				{message ? (
					<p className="m-0 text-danger-700" role="alert">
						{message}
					</p>
				) : null}
				<div className="flex justify-end gap-2">
					<Button
						type="button"
						variant="bordered"
						color="default"
						onClick={onClose}
						disabled={pending}
					>
						{t("cancel")}
					</Button>
					<Button
						type="button"
						color="danger"
						onClick={onConfirm}
						isLoading={pending}
						loadingLabel={title}
					>
						{title}
					</Button>
				</div>
			</div>
		</Dialog>
	);
}
