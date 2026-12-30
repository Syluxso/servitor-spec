package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

const examples = "../../examples/"

func TestRun(t *testing.T) {
	schema := examples + "extract_invoice_v1.payload.schema.json"
	tool := examples + "record_invoice.tool.json"

	tests := []struct {
		name   string
		args   []string
		code   int
		reason string
	}{
		{"envelope_accept", []string{"check-envelope", examples + "extract_invoice_v1.envelope.json", "--payload-schema", schema}, 0, ""},
		{"envelope_flag_first", []string{"check-envelope", "--payload-schema=" + schema, examples + "extract_invoice_v1.envelope.json"}, 0, ""},
		{"envelope_reject", []string{"check-envelope", examples + "reject/session_id.envelope.json", "--payload-schema", schema}, 1, "invalid_envelope"},
		{"payload_reject", []string{"check-envelope", examples + "reject/missing_raw_text.envelope.json", "--payload-schema", schema}, 1, "invalid_payload"},
		{"result_accept", []string{"check-result", examples + "extract_invoice_v1.result.json", "--tool", tool}, 0, ""},
		{"result_reject", []string{"check-result", examples + "reject/prose.result.json", "--tool", tool}, 1, "invalid_result"},
		{"arguments_reject", []string{"check-result", examples + "reject/missing_amount.result.json", "--tool", tool}, 1, "invalid_arguments"},
		{"unknown_tool", []string{"check-result", examples + "reject/unknown_tool.result.json", "--tool", tool}, 1, "unknown_tool"},
		{"no_command", nil, 2, ""},
		{"bad_command", []string{"check-everything"}, 2, ""},
		{"no_payload_schema", []string{"check-envelope", examples + "extract_invoice_v1.envelope.json"}, 2, ""},
		{"no_tool", []string{"check-result", examples + "extract_invoice_v1.result.json"}, 2, ""},
		{"two_inputs", []string{"check-result", examples + "extract_invoice_v1.result.json", examples + "extract_invoice_v1.result.json", "--tool", tool}, 2, ""},
		{"bad_flag", []string{"check-result", "--tools", tool}, 2, ""},
		{"missing_file", []string{"check-envelope", examples + "missing.envelope.json", "--payload-schema", schema}, 2, ""},
		{"tool_twice", []string{"check-result", examples + "extract_invoice_v1.result.json", "--tool", tool, "--tool", tool}, 2, ""},
		{"help", []string{"--help"}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != tt.code {
				t.Fatalf("exit %d, want %d; stdout %q; stderr %q", code, tt.code, stdout.String(), stderr.String())
			}
			if tt.code != 1 {
				if tt.name != "help" && stdout.Len() > 0 {
					t.Fatalf("stdout %q, want nothing", stdout.String())
				}
				return
			}
			var rejection struct {
				Rejected bool   `json:"rejected"`
				Reason   string `json:"reason"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &rejection); err != nil {
				t.Fatalf("stdout is not JSON: %s: %q", err, stdout.String())
			}
			if !rejection.Rejected || rejection.Reason != tt.reason {
				t.Fatalf("stdout %s, want reason %s", stdout.String(), tt.reason)
			}
		})
	}
}
