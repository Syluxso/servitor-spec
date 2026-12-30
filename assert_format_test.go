package spec

import (
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// formatCases pass the protocol schema and every other keyword of their
// payload schema. Only a "format" keyword can reject them.
var formatCases = []fileCase{
	{
		Name:          "bad_received_at",
		Envelope:      "examples/reject/bad_received_at.envelope.json",
		PayloadSchema: "examples/extract_invoice_v1.payload.schema.json",
	},
}

func TestFormatIsAsserted(t *testing.T) {
	envelopeSchema := compile(t, "schemas/envelope.schema.json")

	for _, item := range formatCases {
		t.Run("reject_payload/"+item.Name, func(t *testing.T) {
			env := readValue(t, item.Envelope)
			if err := envelopeSchema.Validate(env); err != nil {
				t.Fatalf("envelope should pass the protocol schema: %s", err)
			}
			payloadSchema := compile(t, item.PayloadSchema)
			if err := payloadSchema.Validate(payloadOf(t, env)); err == nil {
				t.Fatal("payload was accepted")
			}
		})
	}

	t.Run("arguments/date", func(t *testing.T) {
		argSchema := compileValue(t, formatTestValue(t, `{
			"type": "object",
			"properties": {"due_date": {"type": "string", "format": "date"}}
		}`))
		if err := argSchema.Validate(formatTestValue(t, `{"due_date": "2026-01-15"}`)); err != nil {
			t.Fatalf("valid date was rejected: %s", err)
		}
		if err := argSchema.Validate(formatTestValue(t, `{"due_date": "next Tuesday"}`)); err == nil {
			t.Fatal("arguments were accepted")
		}
	})
}

func formatTestValue(t *testing.T, text string) any {
	t.Helper()
	value, err := jsonschema.UnmarshalJSON(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return value
}
