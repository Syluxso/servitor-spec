package spec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type caseFile struct {
	Accept          []acceptCase `json:"accept"`
	RejectEnvelope  []fileCase   `json:"reject_envelope"`
	RejectPayload   []fileCase   `json:"reject_payload"`
	RejectResult    []fileCase   `json:"reject_result"`
	RejectArguments []fileCase   `json:"reject_arguments"`
}

type acceptCase struct {
	Name          string `json:"name"`
	Envelope      string `json:"envelope"`
	PayloadSchema string `json:"payload_schema"`
	Tool          string `json:"tool"`
	Result        string `json:"result"`
}

type fileCase struct {
	Name          string `json:"name"`
	Envelope      string `json:"envelope"`
	PayloadSchema string `json:"payload_schema"`
	Tool          string `json:"tool"`
	Result        string `json:"result"`
}

func TestContract(t *testing.T) {
	envelopeSchema := compile(t, "schemas/envelope.schema.json")
	resultSchema := compile(t, "schemas/result.schema.json")
	toolSchema := compile(t, "schemas/tool.schema.json")

	var cases caseFile
	readJSON(t, "examples/cases.json", &cases)

	for _, item := range cases.Accept {
		t.Run("accept/"+item.Name, func(t *testing.T) {
			env := readValue(t, item.Envelope)
			if err := envelopeSchema.Validate(env); err != nil {
				t.Fatalf("envelope: %s", err)
			}
			payloadSchema := compile(t, item.PayloadSchema)
			if err := payloadSchema.Validate(payloadOf(t, env)); err != nil {
				t.Fatalf("payload: %s", err)
			}
			tool := readValue(t, item.Tool)
			if err := toolSchema.Validate(tool); err != nil {
				t.Fatalf("tool: %s", err)
			}
			result := readValue(t, item.Result)
			if err := resultSchema.Validate(result); err != nil {
				t.Fatalf("result: %s", err)
			}
			if err := validateCalls(t, tool, result); err != nil {
				t.Fatal(err)
			}
		})
	}

	for _, item := range cases.RejectEnvelope {
		t.Run("reject_envelope/"+item.Name, func(t *testing.T) {
			if err := envelopeSchema.Validate(readValue(t, item.Envelope)); err == nil {
				t.Fatal("envelope was accepted")
			}
		})
	}

	for _, item := range cases.RejectPayload {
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

	for _, item := range cases.RejectResult {
		t.Run("reject_result/"+item.Name, func(t *testing.T) {
			if err := resultSchema.Validate(readValue(t, item.Result)); err == nil {
				t.Fatal("result was accepted")
			}
		})
	}

	for _, item := range cases.RejectArguments {
		t.Run("reject_arguments/"+item.Name, func(t *testing.T) {
			tool := readValue(t, item.Tool)
			result := readValue(t, item.Result)
			if err := resultSchema.Validate(result); err != nil {
				t.Fatalf("result should pass the protocol schema: %s", err)
			}
			if err := validateCalls(t, tool, result); err == nil {
				t.Fatal("arguments were accepted")
			}
		})
	}
}

func validateCalls(t *testing.T, tool any, result any) error {
	t.Helper()
	toolObj := tool.(map[string]any)
	name := toolObj["name"].(string)
	argSchema := compileValue(t, toolObj["schema"])
	calls := result.(map[string]any)["tool_calls"].([]any)
	for i, raw := range calls {
		call := raw.(map[string]any)
		if call["name"] != name {
			t.Fatalf("call %d name %v, want %s", i, call["name"], name)
		}
		if err := argSchema.Validate(call["arguments"]); err != nil {
			return err
		}
	}
	return nil
}

func compile(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	schema, err := c.Compile(name)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func compileValue(t *testing.T, value any) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("arguments.schema.json", value); err != nil {
		t.Fatal(err)
	}
	schema, err := c.Compile("arguments.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func readValue(t *testing.T, name string) any {
	t.Helper()
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	value, err := jsonschema.UnmarshalJSON(file)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func readJSON(t *testing.T, name string, dest any) {
	t.Helper()
	body, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("%s: %s", filepath.Base(name), err)
	}
}

func payloadOf(t *testing.T, env any) any {
	t.Helper()
	obj, ok := env.(map[string]any)
	if !ok {
		t.Fatalf("envelope is %T", env)
	}
	return obj["payload"]
}
