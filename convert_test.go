package genaischema

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/jsonschema-go/jsonschema"
)

func TestTypedDefaults(t *testing.T) {
	type options struct {
		Count *int    `default:"2"`
		Maybe *bool   `default:"null"`
		On    bool    `default:"true"`
		Rate  float64 `default:"1.25e-2"`
		Label string  `default:""`
		Text  string  `default:"true"`
	}
	got, err := SchemaFor[options]()
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"Count": "2", "Maybe": "null", "On": "true", "Rate": "1.25e-2", "Label": `""`, "Text": `"true"`} {
		if value := string(got.Properties[key].Default); value != want {
			t.Errorf("default for %s = %s, want %s", key, value, want)
		}
	}
}

func TestInvalidTypedDefaults(t *testing.T) {
	for _, tc := range []struct {
		value any
		kind  string
	}{
		{struct {
			A bool `default:"yes"`
		}{}, "boolean"},
		{struct {
			A uint8 `default:"256"`
		}{}, "integer"},
		{struct {
			A float32 `default:"1e100"`
		}{}, "number"},
		{struct {
			A int `default:"1.5"`
		}{}, "integer"},
	} {
		if _, err := ForValue(tc.value); err == nil || !strings.Contains(err.Error(), "invalid "+tc.kind+" default") {
			t.Errorf("%T: got %v, want invalid %s default error", tc.value, err, tc.kind)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func noAdditionalProperties() *jsonschema.Schema {
	return &jsonschema.Schema{Not: &jsonschema.Schema{}}
}

func TestForValue(t *testing.T) {
	tests := []struct {
		desc  string
		value any
		want  *jsonschema.Schema
	}{
		{
			"simple",
			struct {
				Text    string  `json:"text"`
				Number  float64 `json:"number"`
				Integer int     `json:"integer"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"text":    {Type: "string"},
					"number":  {Type: "number"},
					"integer": {Type: "integer"},
				},
				Required:             []string{"text", "number", "integer"},
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"text", "number", "integer"},
			},
		},
		{
			"nested",
			struct {
				Inner struct {
					Text string `json:"text"`
				} `json:"inner"`
				Array []struct {
					Text string `json:"text"`
				} `json:"array"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"inner": {
						Type: "object",
						Properties: map[string]*jsonschema.Schema{
							"text": {Type: "string"},
						},
						Required:             []string{"text"},
						AdditionalProperties: noAdditionalProperties(),
						PropertyOrder:        []string{"text"},
					},
					"array": {
						Types: []string{"null", "array"},
						Items: &jsonschema.Schema{
							Type: "object",
							Properties: map[string]*jsonschema.Schema{
								"text": {Type: "string"},
							},
							Required:             []string{"text"},
							AdditionalProperties: noAdditionalProperties(),
							PropertyOrder:        []string{"text"},
						},
					},
				},
				Required:             []string{"inner", "array"},
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"inner", "array"},
			},
		},
		{
			"complex",
			struct {
				Text          string   `json:"text" description:"text field" minLength:"1" maxLength:"100"`
				TextPointer   *string  `json:"textPointer"`
				Direction     string   `json:"direction" title:"Direction" description:"Direction of target" enum:"NORTH,SOUTH,EAST,WEST" required:"true"`
				Email         string   `json:"email" format:"email" required:"true"`
				Number        float64  `json:"number" maximum:"100.0"`
				Integer       int      `json:"integer" minimum:"1" default:"2"`
				Abc           string   `json:"abc" pattern:"^[abc]$"`
				ArrayOfString []string `json:"arrayOfString" minItems:"1" maxItems:"10"`
				_             any      `minProperties:"3" maxProperties:"4"`
				_             any      `title:"Complex" description:"Example of complex schema generation"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"text":        {Type: "string", Description: "text field", MinLength: ptr(1), MaxLength: ptr(100)},
					"textPointer": {Types: []string{"null", "string"}},
					"direction":   {Type: "string", Enum: []any{"NORTH", "SOUTH", "EAST", "WEST"}, Title: "Direction", Description: "Direction of target"},
					"abc":         {Type: "string", Pattern: "^[abc]$"},
					"email":       {Type: "string", Format: "email"},
					"number":      {Type: "number", Maximum: ptr(100.0)},
					"integer":     {Type: "integer", Minimum: ptr(1.0), Default: json.RawMessage(`2`)},
					"arrayOfString": {
						Types:    []string{"null", "array"},
						Items:    &jsonschema.Schema{Type: "string"},
						MinItems: ptr(1),
						MaxItems: ptr(10),
					},
				},
				MinProperties:        ptr(3),
				MaxProperties:        ptr(4),
				Required:             []string{"text", "textPointer", "direction", "email", "number", "integer", "abc", "arrayOfString"},
				Title:                "Complex",
				Description:          "Example of complex schema generation",
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"text", "textPointer", "direction", "email", "number", "integer", "abc", "arrayOfString"},
			},
		},
		{
			"nullable_true_on_non_pointer",
			struct {
				Text string `json:"text" nullable:"true"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"text": {Types: []string{"null", "string"}},
				},
				Required:             []string{"text"},
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"text"},
			},
		},
		{
			"nullable_false_on_pointer",
			struct {
				Text *string `json:"text" nullable:"false"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"text": {Type: "string"},
				},
				Required:             []string{"text"},
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"text"},
			},
		},
		{
			"nullable_false_on_slice",
			struct {
				Items []string `json:"items" nullable:"false"`
			}{},
			&jsonschema.Schema{
				Type: "object",
				Properties: map[string]*jsonschema.Schema{
					"items": {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
				},
				Required:             []string{"items"},
				AdditionalProperties: noAdditionalProperties(),
				PropertyOrder:        []string{"items"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			got, err := ForValue(test.value)
			if err != nil {
				t.Fatalf("ForValue() error = %v", err)
			}

			if diff := cmp.Diff(test.want, got, cmpopts.EquateEmpty(), cmpopts.SortSlices(func(a, b string) bool { return a < b })); diff != "" {
				t.Errorf("ForValue() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
