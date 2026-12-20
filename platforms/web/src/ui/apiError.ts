import { create, type DescMessage, type MessageInitShape } from "@bufbuild/protobuf";
import { pathToString } from "@bufbuild/protobuf/reflect";
import { createValidator } from "@bufbuild/protovalidate";
import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfoSchema } from "kden-api/google/rpc/error_details_pb";

const validator = createValidator();

// Returns the names of the fields of a request message that break its rules.
export function invalidFields<Desc extends DescMessage>(
  schema: Desc,
  init: MessageInitShape<Desc>,
): Set<string> {
  const result = validator.validate(schema, create(schema, init));
  const fields = new Set<string>();
  if (result.kind === "invalid") {
    for (const violation of result.violations) {
      const first = violation.field.at(0);
      if (first?.kind === "field") fields.add(first.name);
    }
  }
  return fields;
}

export type FieldViolation = {
  // The path of the field in the message, such as `application.sources[0].path`.
  path: string;
  // The ID of the rule that the input breaks.
  ruleId: string;
};

// Returns the path and the rule ID of each violation of a request message.
export function violations<Desc extends DescMessage>(
  schema: Desc,
  init: MessageInitShape<Desc>,
): FieldViolation[] {
  const result = validator.validate(schema, create(schema, init));
  if (result.kind !== "invalid") return [];
  return result.violations.map((violation) => ({
    path: pathToString(violation.field),
    ruleId: violation.ruleId,
  }));
}

// The reason of an error is the name of an error reason enum in its ErrorInfo (public API spec §10).
export function reasonOf(err: unknown): string | undefined {
  return ConnectError.from(err).findDetails(ErrorInfoSchema)[0]?.reason;
}

export function isNotFound(err: unknown): boolean {
  return ConnectError.from(err).code === Code.NotFound;
}

// A protected call ran outside sudo mode (web spec §9h).
export function isSudoRequired(err: unknown): boolean {
  return reasonOf(err) === "SUDO_REQUIRED";
}

// The save used an etag that another save has replaced (web spec §9j).
export function isStaleEtag(err: unknown): boolean {
  return reasonOf(err) === "STALE_ETAG";
}
