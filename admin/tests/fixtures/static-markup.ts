import { createRequire } from "node:module";
import { join } from "node:path";
import { createRouterTransport } from "@connectrpc/connect";

const requireFromTest = createRequire(join(__dirname, "..", "anchor.js"));

const React = requireFromTest("react") as {
	createElement: (
		type: unknown,
		props?: unknown,
		...children: unknown[]
	) => unknown;
};
const { renderToStaticMarkup } = requireFromTest("react-dom/server") as {
	renderToStaticMarkup: (element: unknown) => string;
};
const { QueryClient, QueryClientProvider } = requireFromTest(
	"@tanstack/react-query",
) as {
	QueryClient: new () => unknown;
	QueryClientProvider: unknown;
};
const { TransportProvider } = requireFromTest("@connectrpc/connect-query") as {
	TransportProvider: unknown;
};

export function staticMarkupWithQueries(element: unknown): string {
	return renderToStaticMarkup(
		React.createElement(
			TransportProvider,
			{ transport: createRouterTransport(() => {}) },
			React.createElement(
				QueryClientProvider,
				{ client: new QueryClient() },
				element,
			),
		),
	);
}
