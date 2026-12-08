import { buyerAppClient } from "@/lib/connect/buyer";
import { sellerAppClient } from "@/lib/connect/seller";
import type { ChatSide } from "./types";

export interface BlockClients {
	buyer: () => ReturnType<typeof buyerAppClient>;
	seller: () => ReturnType<typeof sellerAppClient>;
}

const DEFAULT_CLIENTS: BlockClients = {
	buyer: buyerAppClient,
	seller: sellerAppClient,
};

export async function blockPeerByMessage(
	side: ChatSide,
	messageId: string,
	clients: BlockClients = DEFAULT_CLIENTS,
): Promise<{ changed: boolean }> {
	const source = { case: "messageId" as const, value: messageId };
	const res =
		side === "store"
			? await clients.seller().blockBuyer({ source })
			: await clients.buyer().blockAuthor({ source });
	return { changed: res.changed };
}
