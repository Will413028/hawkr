"use client";

import { loadConnectAndInitialize } from "@stripe/connect-js";
import {
	ConnectAccountOnboarding,
	ConnectComponentsProvider,
} from "@stripe/react-connect-js";
import * as React from "react";

export default function EmbeddedPaymentOnboarding({
	publishableKey,
	fetchClientSecret,
	onExit,
	onLoadError,
}: {
	publishableKey: string;

	fetchClientSecret: () => Promise<string>;
	onExit: () => void;
	onLoadError: () => void;
}) {
	const fetchRef = React.useRef(fetchClientSecret);
	fetchRef.current = fetchClientSecret;
	const [instance] = React.useState(() =>
		loadConnectAndInitialize({
			publishableKey,
			fetchClientSecret: () => fetchRef.current(),
		}),
	);
	return (
		<ConnectComponentsProvider connectInstance={instance}>
			<ConnectAccountOnboarding onExit={onExit} onLoadError={onLoadError} />
		</ConnectComponentsProvider>
	);
}
