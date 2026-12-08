"use client";

import AppIcon from "@/components/shared/AppIcon";
import BrandLogo from "@/components/shared/BrandLogo";
import { useDelegatedSession } from "../state/DelegatedSessionContext";

export default function AdmRail() {
	const { summary, returnUrl, auditUrl } = useDelegatedSession();
	const actorName = summary?.actor.displayName ?? "";

	return (
		<nav className="adm-rail" aria-label="ADM 導覽">
			<div className="adm-rail__brand">
				<BrandLogo variant="mark" tone="light" size="xs" />
				<span>Hawkr</span>
				<span>ADM</span>
			</div>

			<a className="adm-rail__link" href={returnUrl}>
				<AppIcon name="arrow-left" aria-hidden="true" />
				<span>返回 ADM</span>
			</a>

			<a className="adm-rail__link" href={auditUrl}>
				<AppIcon name="clock" aria-hidden="true" />
				<span>操作紀錄</span>
			</a>

			<div className="adm-rail__spacer" />

			<div className="adm-rail__actor">
				<span className="adm-rail__actor-avatar" aria-hidden="true">
					{actorName.slice(0, 1)}
				</span>

				<span className="adm-rail__actor-name" title={actorName}>
					{actorName}
				</span>
				<span className="adm-rail__actor-role">管理員</span>
			</div>
		</nav>
	);
}
