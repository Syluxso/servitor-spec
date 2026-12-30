package spec

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// intentDefinition is one file that matches schemas/intent.schema.json.
// The schema paths in the file are relative to the folder of the file.
type intentDefinition struct {
	Intent        string   `json:"intent"`
	PayloadSchema string   `json:"payload_schema"`
	ContextSchema string   `json:"context_schema"`
	Tools         []string `json:"tools"`

	payload *jsonschema.Schema
	context *jsonschema.Schema
}

// intentCase is one envelope and, if the envelope passes, one result.
// want is empty when the run must pass. Else it is a part of the rejection.
type intentCase struct {
	name     string
	envelope string
	result   string
	want     string
}

var intentCases = []intentCase{
	{
		name:     "accept/extract_invoice_v1",
		envelope: "examples/extract_invoice_v1.envelope.json",
		result:   "examples/extract_invoice_v1.result.json",
	},
	{
		name:     "reject_envelope/unregistered_intent",
		envelope: "examples/reject/unregistered_intent.envelope.json",
		want:     "matches no intent definition",
	},
	{
		name:     "reject_envelope/context_without_schema",
		envelope: "examples/reject/context_without_schema.envelope.json",
		want:     "has no context_schema",
	},
	{
		name:     "reject_payload/missing_raw_text",
		envelope: "examples/reject/missing_raw_text.envelope.json",
		want:     "payload:",
	},
	{
		name:     "reject_result/tool_not_in_intent",
		envelope: "examples/extract_invoice_v1.envelope.json",
		result:   "examples/reject/tool_not_in_intent.result.json",
		want:     "is not listed by intent",
	},
	{
		name:     "reject_arguments/missing_amount",
		envelope: "examples/extract_invoice_v1.envelope.json",
		result:   "examples/reject/missing_amount.result.json",
		want:     "call 0 arguments:",
	},
}

func TestIntentDefinition(t *testing.T) {
	envelopeSchema := compile(t, "schemas/envelope.schema.json")
	resultSchema := compile(t, "schemas/result.schema.json")
	tools := loadIntentTools(t)
	intents := loadIntentDefinitions(t, tools)

	for _, item := range intentCases {
		t.Run(item.name, func(t *testing.T) {
			env := readValue(t, item.envelope)
			if err := envelopeSchema.Validate(env); err != nil {
				t.Fatalf("envelope should pass the protocol schema: %s", err)
			}
			def, err := checkIntentEnvelope(intents, env)
			if err == nil && item.result != "" {
				result := readValue(t, item.result)
				if err := resultSchema.Validate(result); err != nil {
					t.Fatalf("result should pass the protocol schema: %s", err)
				}
				err = checkIntentResult(def, tools, result)
			}
			switch {
			case item.want == "" && err != nil:
				t.Fatal(err)
			case item.want != "" && err == nil:
				t.Fatal("run was accepted")
			case item.want != "" && !strings.Contains(err.Error(), item.want):
				t.Fatalf("rejected for another reason: %s", err)
			}
		})
	}
}

// loadIntentTools loads every examples/*.tool.json. It returns the argument
// schema of each tool, keyed by the tool name.
func loadIntentTools(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	toolSchema := compile(t, "schemas/tool.schema.json")
	files, err := filepath.Glob("examples/*.tool.json")
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]*jsonschema.Schema{}
	for _, file := range files {
		tool := readValue(t, file)
		if err := toolSchema.Validate(tool); err != nil {
			t.Fatalf("%s: %s", file, err)
		}
		obj := tool.(map[string]any)
		name := obj["name"].(string)
		if _, ok := tools[name]; ok {
			t.Fatalf("%s: tool %s is loaded twice", file, name)
		}
		tools[name] = compileValue(t, obj["schema"])
	}
	return tools
}

// loadIntentDefinitions loads every examples/intents/*.intent.json, keyed by
// the intent name. Every tool that a definition lists must be loaded.
func loadIntentDefinitions(t *testing.T, tools map[string]*jsonschema.Schema) map[string]intentDefinition {
	t.Helper()
	intentSchema := compile(t, "schemas/intent.schema.json")
	files, err := filepath.Glob("examples/intents/*.intent.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no intent definition in examples/intents")
	}
	intents := map[string]intentDefinition{}
	for _, file := range files {
		if err := intentSchema.Validate(readValue(t, file)); err != nil {
			t.Fatalf("%s: %s", file, err)
		}
		var def intentDefinition
		readJSON(t, file, &def)
		if _, ok := intents[def.Intent]; ok {
			t.Fatalf("%s: intent %s is defined twice", file, def.Intent)
		}
		for _, name := range def.Tools {
			if _, ok := tools[name]; !ok {
				t.Fatalf("%s: tool %s is not loaded", file, name)
			}
		}
		dir := filepath.Dir(file)
		def.payload = compile(t, filepath.Join(dir, def.PayloadSchema))
		if def.ContextSchema != "" {
			def.context = compile(t, filepath.Join(dir, def.ContextSchema))
		}
		intents[def.Intent] = def
	}
	return intents
}

// checkIntentEnvelope selects the intent definition of env. It checks the
// payload, and the context if there is one, against the schemas it names.
func checkIntentEnvelope(intents map[string]intentDefinition, env any) (intentDefinition, error) {
	obj := env.(map[string]any)
	intent, _ := obj["intent"].(string)
	def, ok := intents[intent]
	if !ok {
		return def, fmt.Errorf("intent %q matches no intent definition", intent)
	}
	if err := def.payload.Validate(obj["payload"]); err != nil {
		return def, fmt.Errorf("payload: %w", err)
	}
	if value, ok := obj["context"]; ok {
		if def.context == nil {
			return def, fmt.Errorf("intent %q has no context_schema, but the envelope has a context", intent)
		}
		if err := def.context.Validate(value); err != nil {
			return def, fmt.Errorf("context: %w", err)
		}
	}
	return def, nil
}

// checkIntentResult checks each call of result. The intent must list the
// tool, and the arguments must match the schema of that tool.
func checkIntentResult(def intentDefinition, tools map[string]*jsonschema.Schema, result any) error {
	calls, _ := result.(map[string]any)["tool_calls"].([]any)
	for i, raw := range calls {
		call := raw.(map[string]any)
		name, _ := call["name"].(string)
		if !slices.Contains(def.Tools, name) {
			return fmt.Errorf("call %d: tool %q is not listed by intent %q", i, name, def.Intent)
		}
		if err := tools[name].Validate(call["arguments"]); err != nil {
			return fmt.Errorf("call %d arguments: %w", i, err)
		}
	}
	return nil
}
