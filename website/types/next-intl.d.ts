import type uiText from "@hawkr/ui-text/messages/zh-TW";
import type messages from "@/messages/zh-TW.json";

declare module "next-intl" {
	interface AppConfig {
		Messages: typeof messages & { uitext: typeof uiText };
	}
}
