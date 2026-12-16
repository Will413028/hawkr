const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export const SUPPORT_EMAIL_MAX_LENGTH = 254;

export const CONTACT_NAME_MAX_LENGTH = 50;

export function validateEmail(value: string): string | null {
	const v = value.trim();
	if (!v) return "請輸入客服電子信箱";
	if (!EMAIL_RE.test(v)) return "Email 格式不正確";
	if ([...v].length > SUPPORT_EMAIL_MAX_LENGTH) {
		return `客服電子信箱最多 ${SUPPORT_EMAIL_MAX_LENGTH} 字`;
	}
	return null;
}

export function validatePhone(value: string): string | null {
	const v = value.trim();
	if (!v) return "請輸入聯絡電話";
	const digits = v.replace(/[\s\-()]/g, "");
	if (!/^\d{8,11}$/.test(digits)) return "電話格式不正確";
	return null;
}

export function validateMobile(value: string): string | null {
	const v = value.trim();
	if (!v) return null;
	const digits = v.replace(/[\s\-()]/g, "");
	if (!/^09\d{8}$/.test(digits)) return "請輸入 09 開頭的 10 碼手機號碼";
	return null;
}

export function validateContactName(value: string): string | null {
	const v = value.trim();
	if (!v) return null;
	if ([...v].length > CONTACT_NAME_MAX_LENGTH) {
		return `聯絡人姓名最多 ${CONTACT_NAME_MAX_LENGTH} 字`;
	}
	return null;
}
