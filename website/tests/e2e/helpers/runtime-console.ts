const GOOGLE_PAY_REPORT_ONLY_FRAME_ANCESTORS =
	/Framing 'https:\/\/pay\.google\.com\/' violates the following report-only Content Security Policy directive: "frame-ancestors 'self'"/;

export function isKnownNonEnforcingConsoleError(message: string): boolean {
	return GOOGLE_PAY_REPORT_ONLY_FRAME_ANCESTORS.test(message);
}
