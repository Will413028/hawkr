import { createClient } from "@connectrpc/connect";
import { CrmAppService } from "@hawkr/api/gen/hawkr/crm/v1/crm_pb";
import { authedTransport } from "./transport";

export function crmAppClient() {
	return createClient(CrmAppService, authedTransport());
}
