import DelegatedAreaUnauthorized from "@/features/delegated-operations/components/DelegatedAreaUnauthorized";

export default function DelegatedAreaUnavailablePage() {
	return (
		<DelegatedAreaUnauthorized reason="這個模組本期未開放代行操作。需要調整時請聯繫賣家本人，或回到 ADM 以平台治理流程處理。" />
	);
}
