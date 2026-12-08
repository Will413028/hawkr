import { getEnv } from "@/lib/config/env";

export function isValidHostname(hostname: string): boolean {
	return /^(?:[a-z0-9_-]+(?:\.[a-z0-9_-]+)*\.?|\[[0-9a-f:.]+\])$/i.test(
		hostname,
	);
}

export function isValidWebsiteUrl(raw: string): boolean {
	if (raw === "") return true;
	try {
		const u = new URL(raw);
		if (u.protocol !== "http:" && u.protocol !== "https:") return false;
		return isValidHostname(u.hostname);
	} catch {
		return false;
	}
}

export function normalizeWebsiteUrl(raw: string): string {
	const trimmed = raw.trim();
	if (trimmed === "") return "";
	return /^https?:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
}

export function isExternalWebsiteUrl(raw: string): boolean {
	const normalized = normalizeWebsiteUrl(raw);
	if (normalized === "") return false;
	try {
		const u = new URL(normalized);
		if (u.protocol !== "http:" && u.protocol !== "https:") return false;
		const host = u.hostname.toLowerCase();
		if (!isValidHostname(host) || host === "localhost") return false;
		const own = new URL(getEnv().webOrigin).hostname
			.toLowerCase()
			.replace(/^www\./, "");
		const bare = host.replace(/^www\./, "");
		return bare !== own && !bare.endsWith(`.${own}`);
	} catch {
		return false;
	}
}
