import { Suspense } from "react";
import { getEnv } from "@/lib/config/env";

const COPY: Record<string, { title: string; body: string }> = {
	handoff_invalid: {
		title: "此代行連結已失效",
		body: "代行連結只能使用一次，且有效期很短。請回到 ADM 商家詳情重新建立代行工作階段。",
	},
	upstream: {
		title: "目前無法開始代行",
		body: "代行營運服務暫時無法使用。請回到 ADM 商家詳情稍後重試；這把連結已經作廢，不要重新整理本頁。",
	},
};

export default function DelegatedUnavailablePage({
	searchParams,
}: {
	searchParams: Promise<{ reason?: string }>;
}) {
	return (
		<Suspense fallback={null}>
			<DelegatedUnavailableContent searchParams={searchParams} />
		</Suspense>
	);
}

async function DelegatedUnavailableContent({
	searchParams,
}: {
	searchParams: Promise<{ reason?: string }>;
}) {
	const { reason } = await searchParams;
	const copy = COPY[reason ?? ""] ?? COPY.handoff_invalid;
	const admOrigin = getEnv().admOrigin;

	return (
		<div className="adm-blocked">
			<div className="adm-blocked__card" role="alert">
				<h1 className="adm-blocked__title">{copy.title}</h1>
				<p className="adm-blocked__body">{copy.body}</p>

				<a
					data-hkui-button=""
					className="adm-blocked__link"
					href={`${admOrigin}/admin/merchants`}
				>
					← 返回 ADM
				</a>
			</div>
		</div>
	);
}
