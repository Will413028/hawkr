"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { Input } from "@/components/ui/Input";
import { formatTaipeiMonthDayTime } from "@/lib/date/taipei";
import {
	readScheduleInput,
	scheduleInputBounds,
	toTaipeiInput,
} from "./scheduleTime";

export default function RescheduleDialog({
	current,
	busy,
	onClose,
	onSubmit,
}: {
	current: string;
	busy: boolean;
	onClose: () => void;
	onSubmit: (publishTime: Date) => void;
}) {
	const t = useTranslations("seller.postSchedule");
	const [value, setValue] = React.useState(() =>
		toTaipeiInput(Date.parse(current)),
	);
	const [error, setError] = React.useState<string | null>(null);
	const bounds = scheduleInputBounds();

	const save = () => {
		const read = readScheduleInput(value);
		if ("problem" in read) {
			setError(t(read.problem));
			return;
		}
		setError(null);
		onSubmit(read.time);
	};

	return (
		<Dialog
			open
			onClose={onClose}
			size="sm"
			title={t("rescheduleTitle")}
			description={t("rescheduleCurrent", {
				time: formatTaipeiMonthDayTime(current),
			})}
			footer={
				<div className="flex w-full justify-end gap-2">
					<Button type="button" variant="bordered" onClick={onClose}>
						{t("cancel")}
					</Button>
					<Button
						type="button"
						isLoading={busy}
						loadingLabel={t("savingTime")}
						disabled={busy}
						onClick={save}
					>
						{t("saveTime")}
					</Button>
				</div>
			}
		>
			<Input
				type="datetime-local"
				variant="bordered"
				size="lg"
				label={t("newTimeLabel")}
				value={value}
				onChange={(e) => setValue(e.target.value)}
				min={bounds.min}
				max={bounds.max}
			/>
			<p className="post-compose__field-desc">{t("timeHint")}</p>
			{error ? (
				<p className="post-compose__error" role="alert">
					{error}
				</p>
			) : null}
		</Dialog>
	);
}
