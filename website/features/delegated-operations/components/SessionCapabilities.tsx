"use client";

import { useTranslations } from "next-intl";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";
import { delegatedCapabilityGroups } from "../labels";
import type { DelegatedCapability } from "../state/session";

export default function SessionCapabilities({
	capabilities,
}: {
	capabilities: readonly DelegatedCapability[];
}) {
	const t = useTranslations("delegatedSession.capabilities");
	const groups = delegatedCapabilityGroups(capabilities);
	const count = groups.reduce((sum, group) => sum + group.labels.length, 0);

	return (
		<DialogTrigger>
			<Button className="adm-chip adm-chip--button">
				{t("trigger", { count })}
			</Button>
			<Popover placement="bottom start" className="adm-capabilities">
				<Dialog aria-label={t("title")} className="adm-capabilities__dialog">
					<dl className="adm-capabilities__list">
						{groups.map((group) => (
							<div key={group.area} className="adm-capabilities__group">
								<dt>{t(`areas.${group.area}`)}</dt>
								{group.labels.map((label) => (
									<dd key={label}>{label}</dd>
								))}
							</div>
						))}
					</dl>
				</Dialog>
			</Popover>
		</DialogTrigger>
	);
}
