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
- `payload` MUST NOT contain free-form unconstrained strings unless the specific envelope schema explicitly allows them.
- An implementation MUST validate the envelope against the protocol schema and against the schema named by `intent` before any model is invoked.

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

The tool set for a run is the tools that the envelope’s Intent Definition lists (below). Implementations SHOULD filter that set further by `constraints` before presenting it to a model.

### Intent Definition

An Intent Definition is data (not a wire message) that an implementation loads. It registers one `intent` (section 3). It binds that intent to its payload schema, its context schema, and its tools.

```json
{
  "intent": "string",
  "payload_schema": "string",
  "context_schema": "string",
  "tools": ["string"]
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `intent` | yes | Intent name (unique within the loaded set). |
| `payload_schema` | yes | Path of the JSON Schema for `payload`, relative to the Intent Definition file. |
| `context_schema` | no | Path of the JSON Schema for `context`, relative to the Intent Definition file. |
| `tools` | yes | Names of the tools that a result for this intent may call. At least one. Each must match a loaded tool name. |

**Rules**
- An envelope whose `intent` matches no loaded Intent Definition MUST be rejected.
- An envelope that has a `context` MUST be rejected if its Intent Definition has no `context_schema`.
- A tool call whose `name` is not in `tools` MUST cause a rejection, even when that tool is loaded.

The schema is `schemas/intent.schema.json`. The example is `examples/intents/extract_invoice_v1.intent.json`.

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
3. Select the tool set: the tools that the Intent Definition lists, optionally filtered by `constraints`.
4. Invoke a model in tool-calling mode with the envelope and tool definitions. The model prompt MUST instruct it to emit only tool calls.
5. Validate the model output:
   - Contains only tool calls
   - Each call names a tool in the tool set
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
- `schemas/intent.schema.json`

`go test .` checks those schemas. The filled example is `examples/extract_invoice_v1.envelope.json` and `examples/extract_invoice_v1.result.json`. Rejected cases are listed in `examples/cases.json`.

Specific envelope and tool schemas are not part of this specification. The invoice files are one example. They must conform to the rules above.
