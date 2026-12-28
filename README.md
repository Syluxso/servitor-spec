# Servitor Protocol

Double-gated agent runs: shaped envelopes in, tool calls only out.

See [SPEC.md](SPEC.md) for the protocol.

Schemas and examples live alongside the spec. Implementations may be written in any language.

```
go test .
```

`go test .` loads `examples/cases.json`. The accept case below must pass. The reject cases must fail.

## Call: extract an invoice

The caller sends `examples/extract_invoice_v1.envelope.json`.

```json
{
  "envelope": "servitor.v1",
  "intent": "extract_invoice_v1",
  "payload": {
    "raw_text": "Invoice #INV-2026-0847 from Acme Corp. Amount due: $1,247.50. Due date: 2026-01-15. PO: PO-4419.",
    "source": "email_attachment",
    "received_at": "2026-12-26T15:30:00Z"
  },
  "constraints": {
    "currency": "USD"
  }
}
```

`intent` selects `examples/extract_invoice_v1.payload.schema.json`. That schema requires `raw_text`. `source` and `received_at` are optional. `constraints` is optional.

The tool is `examples/record_invoice.tool.json`. A valid result is `examples/extract_invoice_v1.result.json`.

```json
{
  "tool_calls": [
    {
      "name": "record_invoice",
      "arguments": {
        "vendor": "Acme Corp",
        "invoice_number": "INV-2026-0847",
        "amount": 1247.5,
        "due_date": "2026-01-15",
        "po_number": "PO-4419",
        "source": "email_attachment"
      }
    }
  ]
}
```

`vendor`, `invoice_number`, `amount`, and `due_date` are required. `po_number` and `source` are optional.

## Call: rejected envelope

`examples/reject/session_id.envelope.json` is not a valid call. The test rejects it because `session_id` is not an envelope field.

```json
{
  "envelope": "servitor.v1",
  "intent": "extract_invoice_v1",
  "session_id": "abc",
  "payload": {
    "raw_text": "Invoice #INV-2026-0847 from Acme Corp."
  }
}
```

The same test also rejects a missing payload, a bad protocol version, free text, a result that is both success and rejection, and tool arguments that omit `amount`. Those files are under `examples/reject/`.
