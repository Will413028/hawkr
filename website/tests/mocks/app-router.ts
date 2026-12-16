import {
	AppRouterContext,
	type AppRouterInstance,
} from "next/dist/shared/lib/app-router-context.shared-runtime";
import React from "react";
import { ViewTransitions } from "@/components/shared/view-transitions";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const noop = () => {};

const routerStub: AppRouterInstance = {
	bfcacheId: "test",
	back: noop,
	forward: noop,
	refresh: noop,
	push: noop,
	replace: noop,
	prefetch: noop,
};

export function withAppRouter(children: React.ReactNode): React.ReactElement {
	return React.createElement(
		IntlTestWrapper,
		null,
		React.createElement(
			AppRouterContext.Provider,
			{ value: routerStub },
			React.createElement(ViewTransitions, null, children),
		),
	);
}
