// Package spec holds the Servitor protocol schemas and a front gate and
// a back gate that check data against them.
package spec

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The protocol schemas of SPEC section 9, built into the package.
//
//go:embed schemas/*.schema.json
var gateSchemaFiles embed.FS

// gateBase names the schemas this package loads. Its compilers read no
// file and no URL, so a payload or tool schema may not $ref another file.
const gateBase = "servitor:///"

// Reasons a gate gives in a Rejection.
const (
	ReasonEnvelope    = "invalid_envelope"  // the input is not JSON or fails the envelope schema
	ReasonPayload     = "invalid_payload"   // the payload fails the schema registered for intent
	ReasonContext     = "invalid_context"   // the envelope has a context, and no context schema is given
	ReasonResult      = "invalid_result"    // the output is not JSON or fails the result schema
	ReasonUnknownTool = "unknown_tool"      // a tool call names no loaded tool
	ReasonArguments   = "invalid_arguments" // a tool call's arguments fail its tool schema
)

// Rejection is a rejection Result, as SPEC section 6 shows it.
type Rejection struct {
	Rejected bool           `json:"rejected"`
	Reason   string         `json:"reason"`
	Details  map[string]any `json:"details,omitempty"`
}

type gateSchemas struct {
	envelope *jsonschema.Schema
	result   *jsonschema.Schema
	tool     *jsonschema.Schema
}

var loadGateSchemas = sync.OnceValues(func() (*gateSchemas, error) {
	c := gateCompiler()
	for _, name := range []string{"envelope", "toolcall", "result", "tool"} {
		body, err := gateSchemaFiles.ReadFile("schemas/" + name + ".schema.json")
		if err != nil {
			return nil, err
		}
		doc, err := gateDecode(body)
		if err != nil {
			return nil, fmt.Errorf("%s schema: %w", name, err)
		}
		if err := c.AddResource(gateBase+"schemas/"+name+".schema.json", doc); err != nil {
			return nil, err
		}
	}
	build := func(name string) (*jsonschema.Schema, error) {
		return c.Compile(gateBase + "schemas/" + name + ".schema.json")
	}
	var s gateSchemas
	var err error
	if s.envelope, err = build("envelope"); err != nil {
		return nil, err
	}
	if s.result, err = build("result"); err != nil {
		return nil, err
	}
	if s.tool, err = build("tool"); err != nil {
		return nil, err
	}
	return &s, nil
})

// CheckEnvelope is the front gate (SPEC section 7, step 2). It checks raw
// input against the envelope schema, then checks its payload against
// payloadSchema, the schema registered for the envelope's intent. It
// returns nil when the envelope may enter, else a Rejection. The error is
// for a payload schema that does not load. It is never about the input.
//
// SPEC section 3 says a context must validate against a schema allowed
// for the envelope. This function takes no context schema, so it rejects
// every envelope that has a context, with reason invalid_context.
func CheckEnvelope(input, payloadSchema []byte) (*Rejection, error) {
	schemas, err := loadGateSchemas()
	if err != nil {
		return nil, err
	}
	payload, err := gateCompile(payloadSchema, "payload.schema.json")
	if err != nil {
		return nil, fmt.Errorf("payload schema: %w", err)
	}
	envelope, err := gateDecode(input)
	if err != nil {
		return gateReject(ReasonEnvelope, err, nil), nil
	}
	if err := schemas.envelope.Validate(envelope); err != nil {
		return gateReject(ReasonEnvelope, err, nil), nil
	}
	obj, _ := envelope.(map[string]any)
	if err := payload.Validate(obj["payload"]); err != nil {
		return gateReject(ReasonPayload, err, nil), nil
	}
	if _, ok := obj["context"]; ok {
		return gateReject(ReasonContext, errGateContext, nil), nil
	}
	return nil, nil
}

// errGateContext is the error line of an envelope that has a context.
var errGateContext = errors.New("context is present, but no context schema is given")

// CheckResult is the back gate (SPEC section 7, step 5). It checks raw
// model output against the result schema. Then, for each tool call, it
// checks that the name is a tool in tools and that the arguments match
// that tool's schema. Each item of tools is a Tool Definition (SPEC
// section 4). It returns nil when the output may leave, else a Rejection.
// A rejection Result passes, as it holds no tool call. The error is for a
// tool definition that does not load. It is never about the output.
func CheckResult(output []byte, tools ...[]byte) (*Rejection, error) {
	schemas, err := loadGateSchemas()
	if err != nil {
		return nil, err
	}
	toolSet, err := gateTools(schemas, tools)
	if err != nil {
		return nil, err
	}
	result, err := gateDecode(output)
	if err != nil {
		return gateReject(ReasonResult, err, nil), nil
	}
	if err := schemas.result.Validate(result); err != nil {
		return gateReject(ReasonResult, err, nil), nil
	}
	obj, _ := result.(map[string]any)
	calls, _ := obj["tool_calls"].([]any)
	for i, raw := range calls {
		call, _ := raw.(map[string]any)
		name, _ := call["name"].(string)
		where := map[string]any{"call": i, "name": name}
		schema, ok := toolSet[name]
		if !ok {
			return &Rejection{Rejected: true, Reason: ReasonUnknownTool, Details: where}, nil
		}
		if err := schema.Validate(call["arguments"]); err != nil {
			return gateReject(ReasonArguments, err, where), nil
		}
	}
	return nil, nil
}

// gateTools checks each Tool Definition against the tool schema and
// compiles its arguments schema. Names must be unique (SPEC section 4).
func gateTools(schemas *gateSchemas, tools [][]byte) (map[string]*jsonschema.Schema, error) {
	set := make(map[string]*jsonschema.Schema, len(tools))
	for i, body := range tools {
		def, err := gateDecode(body)
		if err != nil {
			return nil, fmt.Errorf("tool %d: %w", i, err)
		}
		if err := schemas.tool.Validate(def); err != nil {
			return nil, fmt.Errorf("tool %d: %w", i, err)
		}
		obj, _ := def.(map[string]any)
		name, _ := obj["name"].(string)
		if _, ok := set[name]; ok {
			return nil, fmt.Errorf("tool %d: name %q is loaded twice", i, name)
		}
		c := gateCompiler()
		if err := c.AddResource(gateBase+"tool.schema.json", obj["schema"]); err != nil {
			return nil, fmt.Errorf("tool %q: %w", name, err)
		}
		schema, err := c.Compile(gateBase + "tool.schema.json")
		if err != nil {
			return nil, fmt.Errorf("tool %q: %w", name, err)
		}
		set[name] = schema
	}
	return set, nil
}

// gateCompiler asserts format and loads no file or URL.
func gateCompiler() *jsonschema.Compiler {
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	c.UseLoader(jsonschema.SchemeURLLoader{})
	return c
}

func gateCompile(body []byte, name string) (*jsonschema.Schema, error) {
	doc, err := gateDecode(body)
	if err != nil {
		return nil, err
	}
	c := gateCompiler()
	if err := c.AddResource(gateBase+name, doc); err != nil {
		return nil, err
	}
	return c.Compile(gateBase + name)
}

func gateDecode(body []byte) (any, error) {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	return value, nil
}

// gateReject makes a Rejection. Its details hold one line for each
// failed check, and the fields in where.
func gateReject(reason string, err error, where map[string]any) *Rejection {
	details := map[string]any{"errors": gateErrors(err)}
	for key, value := range where {
		details[key] = value
	}
	return &Rejection{Rejected: true, Reason: reason, Details: details}
}

func gateErrors(err error) []string {
	var verr *jsonschema.ValidationError
	if !errors.As(err, &verr) {
		return []string{err.Error()}
	}
	var lines []string
	seen := map[string]bool{}
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			if line := e.Error(); !seen[line] {
				seen[line] = true
				lines = append(lines, line)
			}
			return
		}
		for _, cause := range e.Causes {
			walk(cause)
		}
	}
	walk(verr)
	return lines
}

// String gives the rejection as JSON.
func (r *Rejection) String() string {
	body, err := json.Marshal(r)
	if err != nil {
		return r.Reason
	}
	return string(body)
}
