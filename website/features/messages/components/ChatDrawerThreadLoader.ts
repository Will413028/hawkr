import type { ComponentType } from "react";

export interface ChatDrawerThreadProps {
	targetId: string;
	embedded?: boolean;
	peerNameHint?: string;
	peerAvatarHint?: string;
}

interface ChatDrawerThreadModule {
	default: ComponentType<ChatDrawerThreadProps>;
}

export interface ChatDrawerThreadResource {
	peek: () => ComponentType<ChatDrawerThreadProps> | null;
	load: () => Promise<ComponentType<ChatDrawerThreadProps>>;
	prewarm: () => void;
}

export function createChatDrawerThreadResource(
	importer: () => Promise<ChatDrawerThreadModule>,
): ChatDrawerThreadResource {
	let loaded: ComponentType<ChatDrawerThreadProps> | null = null;
	let inFlight: Promise<ComponentType<ChatDrawerThreadProps>> | null = null;

	const load = (): Promise<ComponentType<ChatDrawerThreadProps>> => {
		if (loaded) return Promise.resolve(loaded);
		if (inFlight) return inFlight;

		let importRequest: Promise<ChatDrawerThreadModule>;
		try {
			importRequest = importer();
		} catch (error) {
			return Promise.reject(error);
		}
		const imported = importRequest.then((module) => {
			if (!module?.default) {
				throw new Error("Chat drawer thread module has no default export");
			}
			return module.default;
		});
		const tracked = imported.then(
			(component) => {
				if (inFlight === tracked) {
					loaded = component;
					inFlight = null;
				}
				return component;
			},
			(error: unknown) => {
				if (inFlight === tracked) inFlight = null;
				throw error;
			},
		);
		inFlight = tracked;
		return tracked;
	};

	return {
		peek: () => loaded,
		load,
		prewarm: () => {
			void load().catch(() => {});
		},
	};
}

export const chatDrawerThreadResource = createChatDrawerThreadResource(
	() => import("@/features/account/screens/messages/ThreadClient"),
);

export function prewarmChatDrawerThread(): void {
	chatDrawerThreadResource.prewarm();
}
