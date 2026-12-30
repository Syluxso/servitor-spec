# Servitor Protocol

Draft 0.1 — 2026-12-24

## 1. Purpose

Servitor is a protocol for a double-gated agent run.

- **Front gate**: Only a shaped, schema-validated envelope may enter.
- **Back gate**: Only validated tool calls may leave.
- Free-form text is forbidden in both directions.

The protocol defines the wire formats and validation rules. It does not define specific envelopes, tools, models, or sessions.

## 2. Non-goals

- Sessions, memory, or multi-turn loops
- Free-form natural language input or output
- A required implementation language or runtime
- A central registry (registries are optional and out of band)

## 3. Envelope

An Envelope is a JSON object:

```json
{
  "envelope": "servitor.v1",
  "intent": "string",
  "payload": {},
  "context": {},
  "constraints": {}
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `envelope` | yes | Protocol version identifier. Must be `servitor.v1` for this version. |
| `intent` | yes | Name of the registered envelope schema (e.g. `card.claim.v1`). |
| `payload` | yes | Object. Must validate against the schema registered for `intent`. |
| `context` | no | Object. If present, must validate against a schema allowed for this envelope. |
| `constraints` | no | Object. Implementation-defined hints (model preference, max tools, etc.). |

**Rules**
- Unknown fields at the top level MUST be rejected.
- `payload` MUST NOT contain free-form unconstrained strings unless the specific envelope schema explicitly allows them (see Free text below).
- An implementation MUST validate the envelope against the protocol schema and against the schema named by `intent` before any model is invoked.

**Free text**

A string schema in a payload schema is constrained when it has `enum`, `const`, `pattern`, or one of these `format` values: `date-time`, `date`, `time`, `duration`, `hostname`, `ipv4`, `ipv6`, `uri`, `iri`, `uuid`. Other format names do not count. Some of them accept a whole sentence (for example `regex` and `uri-reference`), and a validator may not assert others (for example `idn-email`). A payload schema allows free text in a string schema by adding `"x-servitor-free-text": true` to it:

```json
"raw_text": { "type": "string", "minLength": 1, "x-servitor-free-text": true }
```

- The mark MUST be `true`, on a schema whose `type` is `"string"`.
- Every other place in a payload schema that can accept a string MUST be constrained. The keys of an object are strings too. These places accept any string: the schema `true`; a schema with no `type` (unless it has `enum`, `const`, `$ref`, `allOf`, `anyOf`, or `oneOf`); an object schema whose `additionalProperties` is missing or `true`; the keys of an object schema whose `additionalProperties` is not `false`, unless its `propertyNames` has `enum`, `const`, `pattern`, or a format from the list above; and an array schema whose `items` is missing or `true`.
- `unevaluatedProperties` does not close an object for this rule. Close an object with `"additionalProperties": false`.
- A `$ref` in a payload schema MUST be `#` or start with `#/$defs/`.
- The rule does not judge how strict a constraint is. A loose `pattern` such as `.*` counts, and `hostname`, `uri` and `iri` accept words joined by hyphens.
- An implementation MUST refuse a payload schema that breaks these rules when it loads that schema, before it checks any envelope.
- The mark changes no validation result. Validators ignore it.

## 4. Tool Definition

A Tool Definition is data (not a wire message) that an implementation loads:

```json
{
  "name": "string",
  "description": "string",
  "schema": {},
  "examples": []
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `name` | yes | Tool name (unique within the loaded set). |
| `description` | yes | Human- and model-readable description. |
| `schema` | yes | JSON Schema for the tool’s arguments. |
| `examples` | no | Array of example argument objects. Should be grounded in typical envelopes. |

Implementations SHOULD filter the tool list by the envelope’s `intent` or `constraints` before presenting it to a model.

## 5. Tool Call

A Tool Call is a JSON object:

```json
{
  "name": "string",
  "arguments": {}
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `name` | yes | Must match a loaded tool name. |
| `arguments` | yes | Object. Must validate against the tool’s schema. |

## 6. Result

A successful Result:

```json
{
  "tool_calls": [
    { "name": "...", "arguments": {} }
  ]
}
```

A rejection:

```json
{
  "rejected": true,
  "reason": "string",
  "details": {}
}
```

**Rules**
- A Result MUST contain either `tool_calls` or `rejected: true`, but not both.
- `tool_calls` MUST contain at least one tool call.
- Every tool call MUST validate against its tool schema.
- Implementations SHOULD additionally verify that argument values are grounded in the original envelope (no invented identifiers).
- Free-form text from the model MUST cause a rejection.

## 7. Run

1. Receive raw input.
2. Validate it as an Envelope (protocol schema + intent schema). On failure → rejection.
3. Select the tool set (all loaded tools, or filtered).
4. Invoke a model in tool-calling mode with the envelope and tool definitions. The model prompt MUST instruct it to emit only tool calls.
5. Validate the model output:
   - Contains only tool calls
   - Each call’s arguments validate
6. Return the Result (tool calls or rejection).

No other steps are required by the protocol.

## 8. Versioning

- The `envelope` field identifies the protocol version.
- Envelope schemas and tool schemas are versioned by their own names (`card.claim.v1`, `card.claim.v2`).
- Implementations MUST reject envelopes whose `envelope` value they do not support.
- New optional fields may be added to protocol objects only in a new protocol version.

## 9. Schemas

Normative JSON Schemas:

- `schemas/envelope.schema.json`
- `schemas/toolcall.schema.json`
- `schemas/result.schema.json`
- `schemas/tool.schema.json`

`go test .` checks those schemas. The filled example is `examples/extract_invoice_v1.envelope.json` and `examples/extract_invoice_v1.result.json`. Rejected cases are listed in `examples/cases.json`.

Specific envelope and tool schemas are not part of this specification. The invoice files are one example. They must conform to the rules above.
