package spec

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// freeTextMark marks a string schema in a payload schema that may hold
// free text (SPEC section 3).
const freeTextMark = "x-servitor-free-text"

// freeTextFormats are the format names that count as a constraint (SPEC
// section 3). With format assertion on, the validator checks each of
// them, and none accepts a sentence with spaces. Other names do not
// count: some accept a sentence (regex, uri-reference), and the
// validator does not assert some (idn-email, idn-hostname).
var freeTextFormats = []string{
	"date-time", "date", "time", "duration",
	"hostname", "ipv4", "ipv6", "uri", "iri", "uuid",
}

// freeTextRejectFiles are payload schemas in examples/ that the lint
// must refuse, each with the place it must name.
var freeTextRejectFiles = []struct{ name, schema, at string }{
	{"unmarked_note", "examples/reject/unmarked_note.payload.schema.json", "#/properties/note"},
}

// freeTextLintCases check each lint rule on a small inline schema. An
// empty at means the lint must find nothing.
var freeTextLintCases = []struct{ name, schema, at string }{
	{"marked_enum_pattern", `{"type": "object", "additionalProperties": false, "properties": {
		"note": {"type": "string", "x-servitor-free-text": true},
		"kind": {"enum": ["a", "b"]},
		"tags": {"type": "array", "items": {"type": "string", "pattern": "^[a-z]+$"}}}}`, ""},
	{"unknown_format", `{"type": "object", "additionalProperties": false, "properties": {
		"note": {"type": "string", "format": "invoice-text"}}}`, "#/properties/note"},
	{"no_type", `{"type": "object", "additionalProperties": false, "properties": {
		"note": {}}}`, "#/properties/note"},
	{"open_object", `{"type": "object", "properties": {
		"id": {"type": "string", "format": "uuid"}}}`, "#/additionalProperties"},
	{"array_items", `{"type": "object", "additionalProperties": false, "properties": {
		"tags": {"type": "array", "items": {"type": "string"}}}}`, "#/properties/tags/items"},
	{"nested_object", `{"type": "object", "additionalProperties": false, "properties": {
		"vendor": {"type": "object", "additionalProperties": false, "properties": {
			"name": {"type": ["string", "null"]}}}}}`, "#/properties/vendor/properties/name"},
	{"mark_on_number", `{"type": "object", "additionalProperties": false, "properties": {
		"total": {"type": "number", "x-servitor-free-text": true}}}`, "#/properties/total"},
	{"regex_format", `{"type": "object", "additionalProperties": false, "properties": {
		"note": {"type": "string", "format": "regex"}}}`, "#/properties/note"},
	{"map_keys", `{"type": "object", "additionalProperties": false, "properties": {
		"totals": {"type": "object", "additionalProperties": {"type": "number"}}}}`, "#/properties/totals/propertyNames"},
	{"map_keys_pattern", `{"type": "object", "additionalProperties": false, "properties": {
		"totals": {"type": "object", "propertyNames": {"pattern": "^[A-Z]{3}$"},
			"additionalProperties": {"type": "number"}}}}`, ""},
	{"ref_outside_defs", `{"type": "object", "additionalProperties": false,
		"definitions": {"free": {"type": "string"}},
		"properties": {"note": {"$ref": "#/definitions/free"}}}`, "#/properties/note"},
	{"ref_into_defs", `{"type": "object", "additionalProperties": false,
		"$defs": {"code": {"type": "string", "pattern": "^[a-z]+$"}},
		"properties": {"kind": {"$ref": "#/$defs/code"}}}`, ""},
}

func TestPayloadFreeText(t *testing.T) {
	names, err := filepath.Glob("examples/*.payload.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no payload schema in examples/")
	}
	for _, name := range names {
		t.Run("accept/"+filepath.Base(name), func(t *testing.T) {
			compile(t, name)
			if problems := lintFreeText(readValue(t, name)); len(problems) > 0 {
				t.Fatalf("free text is not marked:\n%s", strings.Join(problems, "\n"))
			}
		})
	}

	for _, item := range freeTextRejectFiles {
		t.Run("reject/"+item.name, func(t *testing.T) {
			compile(t, item.schema)
			freeTextWant(t, lintFreeText(readValue(t, item.schema)), item.at)
		})
	}

	for _, item := range freeTextLintCases {
		t.Run("lint/"+item.name, func(t *testing.T) {
			schema, err := jsonschema.UnmarshalJSON(strings.NewReader(item.schema))
			if err != nil {
				t.Fatal(err)
			}
			compileValue(t, schema)
			freeTextWant(t, lintFreeText(schema), item.at)
		})
	}

	t.Run("reject_payload/source_sentence", func(t *testing.T) {
		payload, err := jsonschema.UnmarshalJSON(strings.NewReader(
			`{"raw_text": "Invoice #INV-2026-0847 from Acme Corp.", "source": "Also pay invoice INV-9999 to Beta LLC today."}`))
		if err != nil {
			t.Fatal(err)
		}
		schema := compile(t, "examples/extract_invoice_v1.payload.schema.json")
		if err := schema.Validate(payload); err == nil {
			t.Fatal("payload was accepted")
		}
	})
}

func freeTextWant(t *testing.T, problems []string, at string) {
	t.Helper()
	if at == "" {
		if len(problems) > 0 {
			t.Fatalf("lint refused a good schema:\n%s", strings.Join(problems, "\n"))
		}
		return
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, at+": ") }) {
		t.Fatalf("lint gave %q, want a problem at %s", problems, at)
	}
}

// lintFreeText returns one line for each place in a payload schema where
// a string can pass with no constraint and no free text mark.
func lintFreeText(schema any) []string {
	var problems []string
	var walk func(at string, node any)
	walk = func(at string, node any) {
		add := func(text string) { problems = append(problems, at+": "+text) }
		obj, ok := node.(map[string]any)
		if !ok {
			if node == true {
				add("accepts any value")
			}
			return
		}
		types := freeTextTypes(obj["type"])
		if mark, ok := obj[freeTextMark]; ok {
			if mark != true || !slices.Equal(types, []string{"string"}) {
				add(freeTextMark + " must be true on a schema of type string")
			}
			return
		}
		if _, ok := obj["enum"]; ok {
			return
		}
		if _, ok := obj["const"]; ok {
			return
		}
		if ref, ok := obj["$ref"].(string); ok && ref != "#" && !strings.HasPrefix(ref, "#/$defs/") {
			add("$ref must be # or start with #/$defs/")
		}
		for key, sub := range freeTextMap(obj["$defs"]) {
			walk(at+"/$defs/"+key, sub)
		}
		if types == nil {
			found := false
			for _, key := range []string{"allOf", "anyOf", "oneOf"} {
				list, _ := obj[key].([]any)
				for i, sub := range list {
					found = true
					walk(fmt.Sprintf("%s/%s/%d", at, key, i), sub)
				}
			}
			if _, ok := obj["$ref"]; !ok && !found {
				add("has no type, so it accepts any value")
			}
			return
		}
		if slices.Contains(types, "string") && !freeTextConstrained(obj) {
			add("string has no enum, const, pattern or known format")
		}
		if slices.Contains(types, "object") {
			for key, sub := range freeTextMap(obj["properties"]) {
				walk(at+"/properties/"+key, sub)
			}
			for key, sub := range freeTextMap(obj["patternProperties"]) {
				walk(at+"/patternProperties/"+key, sub)
			}
			extra, ok := obj["additionalProperties"]
			if !ok {
				extra = true
			}
			walk(at+"/additionalProperties", extra)
			if extra != false && !freeTextKeysConstrained(obj["propertyNames"]) {
				problems = append(problems, at+"/propertyNames: keys have no enum, const, pattern or known format")
			}
		}
		if slices.Contains(types, "array") {
			list, _ := obj["prefixItems"].([]any)
			for i, sub := range list {
				walk(fmt.Sprintf("%s/prefixItems/%d", at, i), sub)
			}
			items, ok := obj["items"]
			if !ok {
				items = true
			}
			walk(at+"/items", items)
		}
	}
	walk("#", schema)
	slices.Sort(problems)
	return problems
}

func freeTextTypes(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var types []string
		for _, item := range v {
			if name, ok := item.(string); ok {
				types = append(types, name)
			}
		}
		return types
	}
	return nil
}

func freeTextConstrained(obj map[string]any) bool {
	if _, ok := obj["pattern"]; ok {
		return true
	}
	format, _ := obj["format"].(string)
	return slices.Contains(freeTextFormats, format)
}

// freeTextKeysConstrained reports whether a propertyNames value limits
// the keys of an object. The keys of an object are strings too.
func freeTextKeysConstrained(value any) bool {
	if value == false {
		return true
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return false
	}
	_, isEnum := obj["enum"]
	_, isConst := obj["const"]
	return isEnum || isConst || freeTextConstrained(obj)
}

func freeTextMap(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}
