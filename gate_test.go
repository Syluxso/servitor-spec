package spec

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Files a case in examples/cases.json may leave out.
const (
	gatePayloadSchema = "examples/extract_invoice_v1.payload.schema.json"
	gateTool          = "examples/record_invoice.tool.json"
)

// gateRejectTool lists results that call a tool the set does not hold.
var gateRejectTool = []fileCase{
	{Name: "unknown_tool", Result: "examples/reject/unknown_tool.result.json", Tool: gateTool},
}

// TestGates runs every case of examples/cases.json through the package.
func TestGates(t *testing.T) {
	var cases caseFile
	readJSON(t, "examples/cases.json", &cases)

	for _, item := range cases.Accept {
		t.Run("accept/"+item.Name, func(t *testing.T) {
			gateWant(t, "", gateEnvelope(t, item.Envelope, item.PayloadSchema))
			gateWant(t, "", gateResult(t, item.Result, item.Tool))
		})
	}
	for _, item := range cases.RejectEnvelope {
		t.Run("reject_envelope/"+item.Name, func(t *testing.T) {
			gateWant(t, ReasonEnvelope, gateEnvelope(t, item.Envelope, item.PayloadSchema))
		})
	}
	for _, item := range cases.RejectPayload {
		t.Run("reject_payload/"+item.Name, func(t *testing.T) {
			gateWant(t, ReasonPayload, gateEnvelope(t, item.Envelope, item.PayloadSchema))
		})
	}
	for _, item := range cases.RejectResult {
		t.Run("reject_result/"+item.Name, func(t *testing.T) {
			gateWant(t, ReasonResult, gateResult(t, item.Result, item.Tool))
		})
	}
	for _, item := range cases.RejectArguments {
		t.Run("reject_arguments/"+item.Name, func(t *testing.T) {
			gateWant(t, ReasonArguments, gateResult(t, item.Result, item.Tool))
		})
	}
	for _, item := range gateRejectTool {
		t.Run("reject_tool/"+item.Name, func(t *testing.T) {
			rejection := gateResult(t, item.Result, item.Tool)
			gateWant(t, ReasonUnknownTool, rejection)
			if rejection.Details["name"] != "pay_invoice" || rejection.Details["call"] != 0 {
				t.Fatalf("details %v, want call 0 and name pay_invoice", rejection.Details)
			}
		})
	}
}

// TestGateInline checks inputs that need no file.
func TestGateInline(t *testing.T) {
	schema := gateRead(t, gatePayloadSchema)
	tool := gateRead(t, gateTool)
	note := []byte(`{"name": "note_vendor", "description": "Note a vendor.", "schema": {"type": "object", "required": ["vendor"]}}`)
	invoice := `{"name": "record_invoice", "arguments": {"vendor": "Acme Corp", "invoice_number": "INV-1", "amount": 1, "due_date": "2026-01-15"}}`

	tests := []struct {
		name      string
		rejection *Rejection
		want      string
	}{
		{"envelope_not_json", gateCheckEnvelope(t, []byte(`{"envelope": `), schema), ReasonEnvelope},
		{"envelope_format", gateCheckEnvelope(t, []byte(`{"envelope": "servitor.v1", "intent": "extract_invoice_v1", "payload": {"raw_text": "x", "received_at": "yesterday afternoon"}}`), schema), ReasonPayload},
		{"envelope_context", gateCheckEnvelope(t, []byte(`{"envelope": "servitor.v1", "intent": "extract_invoice_v1", "payload": {"raw_text": "x"}, "context": {"note": "Pay this one first."}}`), schema), ReasonContext},
		{"envelope_context_empty", gateCheckEnvelope(t, []byte(`{"envelope": "servitor.v1", "intent": "extract_invoice_v1", "payload": {"raw_text": "x"}, "context": {}}`), schema), ReasonContext},
		{"result_not_json", gateCheckResult(t, []byte(`tool_calls: none`), tool), ReasonResult},
		{"result_rejection", gateCheckResult(t, []byte(`{"rejected": true, "reason": "free_text"}`)), ""},
		{"two_tools", gateCheckResult(t, []byte(`{"tool_calls": [`+invoice+`, {"name": "note_vendor", "arguments": {"vendor": "Acme Corp"}}]}`), tool, note), ""},
		{"two_tools_second_args", gateCheckResult(t, []byte(`{"tool_calls": [`+invoice+`, {"name": "note_vendor", "arguments": {}}]}`), tool, note), ReasonArguments},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gateWant(t, tt.want, tt.rejection)
		})
	}
}

// TestGateLoadErrors checks that a schema or tool that does not load is
// an error, not a rejection.
func TestGateLoadErrors(t *testing.T) {
	envelope := gateRead(t, "examples/extract_invoice_v1.envelope.json")
	result := gateRead(t, "examples/extract_invoice_v1.result.json")
	tool := gateRead(t, gateTool)

	tests := []struct {
		name string
		err  error
		want string
	}{
		{"payload_schema_not_json", gateErr(CheckEnvelope(envelope, []byte(`{`))), "payload schema: not JSON"},
		{"payload_schema_bad", gateErr(CheckEnvelope(envelope, []byte(`{"type": "nothing"}`))), "payload schema:"},
		{"payload_schema_ref", gateErr(CheckEnvelope(envelope, []byte(`{"$ref": "other.schema.json"}`))), "payload schema:"},
		{"tool_not_json", gateErr(CheckResult(result, []byte(`[`))), "tool 0: not JSON"},
		{"tool_no_schema", gateErr(CheckResult(result, []byte(`{"name": "record_invoice", "description": "x"}`))), "tool 0:"},
		{"tool_twice", gateErr(CheckResult(result, tool, tool)), `tool 1: name "record_invoice" is loaded twice`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err == nil {
				t.Fatal("no error")
			}
			if !strings.Contains(tt.err.Error(), tt.want) {
				t.Fatalf("error %q, want %q", tt.err, tt.want)
			}
		})
	}
}

// gateWant checks that the gate gave reason, or accepted when reason is
// empty. A rejection must itself be a valid Result.
func gateWant(t *testing.T, reason string, rejection *Rejection) {
	t.Helper()
	if reason == "" {
		if rejection != nil {
			t.Fatalf("rejected: %s", rejection)
		}
		return
	}
	if rejection == nil {
		t.Fatalf("accepted, want %s", reason)
	}
	if !rejection.Rejected || rejection.Reason != reason {
		t.Fatalf("got %s, want reason %s", rejection, reason)
	}
	body, err := json.Marshal(rejection)
	if err != nil {
		t.Fatal(err)
	}
	if again := gateCheckResult(t, body); again != nil {
		t.Fatalf("rejection is not a valid Result: %s", again)
	}
}

func gateEnvelope(t *testing.T, envelope, payloadSchema string) *Rejection {
	t.Helper()
	if payloadSchema == "" {
		payloadSchema = gatePayloadSchema
	}
	return gateCheckEnvelope(t, gateRead(t, envelope), gateRead(t, payloadSchema))
}

func gateResult(t *testing.T, result, tool string) *Rejection {
	t.Helper()
	if tool == "" {
		tool = gateTool
	}
	return gateCheckResult(t, gateRead(t, result), gateRead(t, tool))
}

func gateCheckEnvelope(t *testing.T, input, payloadSchema []byte) *Rejection {
	t.Helper()
	rejection, err := CheckEnvelope(input, payloadSchema)
	if err != nil {
		t.Fatal(err)
	}
	return rejection
}

func gateCheckResult(t *testing.T, output []byte, tools ...[]byte) *Rejection {
	t.Helper()
	rejection, err := CheckResult(output, tools...)
	if err != nil {
		t.Fatal(err)
	}
	return rejection
}

func gateErr(_ *Rejection, err error) error {
	return err
}

func gateRead(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
