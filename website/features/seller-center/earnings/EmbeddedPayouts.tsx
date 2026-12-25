"use client";

import { loadConnectAndInitialize } from "@stripe/connect-js";
import {
	ConnectBalances,
	ConnectComponentsProvider,
	ConnectPayoutsList,
} from "@stripe/react-connect-js";
import * as React from "react";

export default function EmbeddedPayouts({
	publishableKey,
	fetchClientSecret,
	onLoadError,
}: {
	publishableKey: string;

	fetchClientSecret: () => Promise<string>;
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
			<ConnectBalances onLoadError={onLoadError} />
			<ConnectPayoutsList onLoadError={onLoadError} />
		</ConnectComponentsProvider>
	);
}
