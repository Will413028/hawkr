import { InvoiceProviderAccountStatus } from "@/lib/codemeta/enums";

export type AmegoPillTone = "idle" | "pending" | "ok" | "alert";

export interface AmegoSetupState {
	step: number;
	pillTone: AmegoPillTone;
	pillLabel: string;

	canActivate: boolean;

	credentialEditable: boolean;

	canVerify: boolean;

	activated: boolean;

	terminal: boolean;

	unknown: boolean;
}

const S = InvoiceProviderAccountStatus;

export function amegoSetupState(
	status: string,
	hasCutover: boolean,
): AmegoSetupState {
	const base: AmegoSetupState = {
		step: 2,
		pillTone: "idle",
		pillLabel: "尚未串接",
		canActivate: false,
		credentialEditable: true,
		canVerify: false,
		activated: false,
		terminal: false,
		unknown: false,
	};

	switch (status) {
		case S.NOT_STARTED:
			return base;
		case S.NOT_CONFIGURED:
			return { ...base, pillLabel: "尚未設定憑證" };

		case S.CREDENTIAL_SUBMITTED:
			return {
				...base,
				step: 3,
				pillTone: "pending",
				pillLabel: "待測試",
				credentialEditable: false,
				canVerify: true,
			};
		case S.CREDENTIAL_VERIFYING:
			return {
				...base,
				step: 3,
				pillTone: "pending",
				pillLabel: "待測試",
				credentialEditable: false,
				canVerify: true,
			};

		case S.INVALID_CREDENTIAL:
			return {
				...base,
				pillTone: "alert",
				pillLabel: "憑證錯誤",
				canVerify: true,
			};
		case S.PROVIDER_REJECTED:
			return {
				...base,
				pillTone: "alert",
				pillLabel: "服務商拒絕",
				canVerify: true,
			};
		case S.PROVIDER_UNAVAILABLE:
			return {
				...base,
				step: 3,
				pillTone: "alert",
				pillLabel: "服務商無法連線",
				credentialEditable: false,
				canVerify: true,
			};

		case S.ACTIVE:
			return activeLike(base, hasCutover, "測試成功", "已啟用", "ok");
		case S.DEGRADED:
			return activeLike(base, hasCutover, "降級中", "降級中", "pending");

		case S.ROTATION_PENDING:
			return {
				...base,
				step: 5,
				pillTone: "pending",
				pillLabel: "憑證更新中",
				credentialEditable: false,
				activated: hasCutover,
			};

		case S.SUSPENDED:
			return terminalState(base, "已停用");
		case S.REVOKED:
			return terminalState(base, "已作廢");

		case S.CONFIG_ERROR:
			return {
				...base,
				pillTone: "alert",
				pillLabel: "配置錯誤",
				credentialEditable: false,
			};

		default:
			return {
				...base,
				pillLabel: "狀態更新中",
				credentialEditable: false,
				unknown: true,
			};
	}
}

function activeLike(
	base: AmegoSetupState,
	hasCutover: boolean,
	labelBeforeCutover: string,
	labelAfterCutover: string,
	tone: AmegoPillTone,
): AmegoSetupState {
	return {
		...base,
		step: hasCutover ? 5 : 4,
		pillTone: tone,
		pillLabel: hasCutover ? labelAfterCutover : labelBeforeCutover,
		canActivate: true,
		credentialEditable: false,
		canVerify: true,
		activated: hasCutover,
	};
}

function terminalState(base: AmegoSetupState, label: string): AmegoSetupState {
	return {
		...base,
		step: 5,
		pillTone: "alert",
		pillLabel: label,
		credentialEditable: false,
		terminal: true,
	};
}

export function amegoProgressPercent(step: number): number {
	const clamped = Math.min(Math.max(step, 1), 5);
	return Math.round(((clamped - 1) / 4) * 100);
}
