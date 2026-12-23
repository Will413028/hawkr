"use client";

import { useTranslations } from "next-intl";
import { Input } from "@/components/ui/Input";
import { scheduleInputBounds } from "./scheduleTime";

export type ReleaseChoice = "publish" | "schedule" | "draft";

const CHOICES = [
	{ value: "publish", label: "releaseNow", hint: "releaseNowHint" },
	{
		value: "schedule",
		label: "releaseSchedule",
		hint: "releaseScheduleHint",
	},
	{ value: "draft", label: "releaseDraft", hint: "releaseDraftHint" },
] as const;

export default function PostReleaseFields({
	value,
	canPublish,
	scheduledAt,
	onChange,
	onScheduledAtChange,
}: {
	value: ReleaseChoice;
	canPublish: boolean;
	scheduledAt: string;
	onChange: (value: ReleaseChoice) => void;
	onScheduledAtChange: (value: string) => void;
}) {
	const t = useTranslations("seller.postComposer");
	const tSchedule = useTranslations("seller.postSchedule");
	const bounds = scheduleInputBounds();
	const choices = canPublish
		? CHOICES
		: CHOICES.filter((choice) => choice.value === "draft");

	return (
		<section className="post-compose__card">
			<fieldset className="post-compose__release">
				<legend>{t("releaseLegend")}</legend>
				{choices.map((choice) => (
					<div key={choice.value}>
						<label className="post-compose__release-option">
							<input
								type="radio"
								name="post-release"
								value={choice.value}
								checked={value === choice.value}
								onChange={() => onChange(choice.value)}
								aria-label={t(choice.label)}
							/>
							<span>
								<strong>{t(choice.label)}</strong>
								<small>{t(choice.hint)}</small>
							</span>
						</label>
						{choice.value === "schedule" && value === "schedule" ? (
							<div className="post-compose__release-time">
								<Input
									type="datetime-local"
									variant="bordered"
									size="lg"
									label={tSchedule("timeLabel")}
									value={scheduledAt}
									onChange={(e) => onScheduledAtChange(e.target.value)}
									min={bounds.min}
									max={bounds.max}
								/>
								<p className="post-compose__field-desc">
									{tSchedule("timeHint")}
								</p>
							</div>
						) : null}
					</div>
				))}
			</fieldset>
			{canPublish ? null : (
				<p className="post-compose__field-desc">{t("publishDenied")}</p>
			)}
		</section>
	);
}
