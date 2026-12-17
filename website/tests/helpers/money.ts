import { create } from "@bufbuild/protobuf";
import { MoneySchema } from "@hawkr/api/gen/google/type/money_pb";
import { minorToMoney } from "@hawkr/api/proto/money";

export function twd(minor: number | bigint) {
	return create(MoneySchema, minorToMoney("TWD", minor));
}
