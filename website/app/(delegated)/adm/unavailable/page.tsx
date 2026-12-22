import { getEnv } from "@/lib/config/env";

export default function DelegatedUnavailablePage() {
	const admOrigin = getEnv().admOrigin;

	return (
		<div className="adm-blocked">
			<div className="adm-blocked__card" role="alert">
				<h1 className="adm-blocked__title">目前無法開始代行</h1>
				<p className="adm-blocked__body">
					請回到 ADM 商家詳情重新建立代行工作階段。
				</p>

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
