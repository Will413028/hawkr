import {
	Code,
	ConnectError,
	createClient,
	createRouterTransport,
} from "@connectrpc/connect";
import { BuyerProcurementAppService } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";

export type ProcurementHandlers = Record<
	string,
	((request: never) => unknown) | undefined
>;

export function fakeProcurementClient(handlers: ProcurementHandlers) {
	return createClient(
		BuyerProcurementAppService,
		createRouterTransport(({ service }) => {
			const impl: Record<string, unknown> = {};
			for (const method of BuyerProcurementAppService.methods) {
				const name = method.localName;
				impl[name] =
					method.methodKind === "server_streaming"
						? async function* (request: never) {
								const handler = handlers[name];
								if (!handler) {
									throw new ConnectError(
										`${name} unimplemented`,
										Code.Unimplemented,
									);
								}
								yield* (await handler(request)) as Iterable<unknown>;
							}
						: (request: never) => {
								const handler = handlers[name];
								if (!handler) {
									throw new ConnectError(
										`${name} unimplemented`,
										Code.Unimplemented,
									);
								}
								return handler(request);
							};
			}
			service(BuyerProcurementAppService, impl as never);
		}),
	);
}

const closedStoreText = () => "已關閉的店家";
const defaultErrorText = (code: number) => `default-${code}`;

export const uiTextStub = {
	useUiText: () => closedStoreText,
	uiTextFor: () => closedStoreText,
	optionalText: (_ut: unknown, m: unknown) =>
		m === undefined ? undefined : "x",
	useDefaultErrorText: () => defaultErrorText,
	defaultErrorTextFor: () => defaultErrorText,
};
