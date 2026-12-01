package genaischema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// SchemaFor returns a JSON Schema for T, with custom struct tag post-processing applied.
func SchemaFor[T any]() (*jsonschema.Schema, error) {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		return nil, err
	}
	return schema, applyStructTagsForType(reflect.TypeFor[T](), schema)
}

// ForValue returns a JSON Schema for the given value, with custom struct tag post-processing applied.
func ForValue(value any) (*jsonschema.Schema, error) {
	schema, err := jsonschema.ForType(reflect.TypeOf(value), nil)
	if err != nil {
		return nil, err
	}
	return schema, applyStructTagsForType(reflect.TypeOf(value), schema)
}

// applyStructTagsForType walks the Go type in parallel with the schema tree,
// reading custom struct tags and patching the schema.
func applyStructTagsForType(t reflect.Type, schema *jsonschema.Schema) error {
	// Unwrap pointer/slice to get to the struct.
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil
	}

	return applyStructTagsToObject(t, schema)
}

func applyStructTagsToObject(t reflect.Type, schema *jsonschema.Schema) error {
	for i := range t.NumField() {
		field := t.Field(i)

		// Handle blank-name fields (struct-level tags like `_ any \`title:"..."\``).
		if field.Name == "_" {
			if err := applyDefaultTag(field, schema); err != nil {
				return err
			}
			applyFieldTags(field, schema)
			continue
		}

		// Skip unexported fields.
		if !field.IsExported() {
			continue
		}

		// Determine the JSON property name.
		jsonName := jsonFieldName(field)
		if jsonName == "-" {
			continue
		}

		propSchema, ok := schema.Properties[jsonName]
		if !ok {
			continue
		}

		applyFieldTags(field, propSchema)
		if err := applyDefaultTag(field, propSchema); err != nil {
			return err
		}

		// Handle required tag.
		if field.Tag.Get("required") == "true" {
			if !slices.Contains(schema.Required, jsonName) {
				schema.Required = append(schema.Required, jsonName)
			}
		}

		// Recurse into nested structs and slices/arrays of structs.
		ft := field.Type
		for ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct {
			if err := applyStructTagsToObject(ft, propSchema); err != nil {
				return err
			}
		} else if ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array {
			elemType := ft.Elem()
			for elemType.Kind() == reflect.Ptr {
				elemType = elemType.Elem()
			}
			if elemType.Kind() == reflect.Struct && propSchema.Items != nil {
				if err := applyStructTagsToObject(elemType, propSchema.Items); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func applyFieldTags(field reflect.StructField, schema *jsonschema.Schema) {
	if v := field.Tag.Get("description"); v != "" {
		schema.Description = v
	}
	if v := field.Tag.Get("title"); v != "" {
		schema.Title = v
	}
	if v, err := strconv.Atoi(field.Tag.Get("minItems")); err == nil {
		schema.MinItems = &v
	}
	if v, err := strconv.Atoi(field.Tag.Get("maxItems")); err == nil {
		schema.MaxItems = &v
	}
	if v, err := strconv.Atoi(field.Tag.Get("minLength")); err == nil {
		schema.MinLength = &v
	}
	if v, err := strconv.Atoi(field.Tag.Get("maxLength")); err == nil {
		schema.MaxLength = &v
	}
	if v, err := strconv.ParseFloat(field.Tag.Get("minimum"), 64); err == nil {
		schema.Minimum = &v
	}
	if v, err := strconv.ParseFloat(field.Tag.Get("maximum"), 64); err == nil {
		schema.Maximum = &v
	}
	if v, err := strconv.Atoi(field.Tag.Get("minProperties")); err == nil {
		schema.MinProperties = &v
	}
	if v, err := strconv.Atoi(field.Tag.Get("maxProperties")); err == nil {
		schema.MaxProperties = &v
	}
	if v := field.Tag.Get("format"); v != "" {
		schema.Format = v
	}
	if v := field.Tag.Get("pattern"); v != "" {
		schema.Pattern = v
	}
	if v := field.Tag.Get("enum"); v != "" {
		schema.Enum = splitEnum(v)
	}
	switch field.Tag.Get("nullable") {
	case "true":
		// Non-pointer type but schema should allow null.
		// Type:"string" → Types:["null","string"]
		if schema.Type != "" {
			schema.Types = []string{"null", schema.Type}
			schema.Type = ""
		} else if !slices.Contains(schema.Types, "null") {
			schema.Types = append([]string{"null"}, schema.Types...)
		}
	case "false":
		// Pointer type but schema should disallow null.
		// Types:["null","string"] → Type:"string"
		filtered := make([]string, 0, len(schema.Types))
		for _, t := range schema.Types {
			if t != "null" {
				filtered = append(filtered, t)
			}
		}
		switch len(filtered) {
		case 1:
			schema.Type = filtered[0]
			schema.Types = nil
		default:
			schema.Types = filtered
		}
	}
}

func applyDefaultTag(field reflect.StructField, schema *jsonschema.Schema) error {
	value, ok := field.Tag.Lookup("default")
	if !ok {
		return nil
	}
	kind := schema.Type
	if kind == "" && len(schema.Types) == 2 && slices.Contains(schema.Types, "null") {
		for _, name := range schema.Types {
			if name != "null" {
				kind = name
			}
		}
	}
	if kind != "integer" && kind != "number" && kind != "boolean" {
		if value == "" && kind != "string" {
			return nil
		}
		schema.Default, _ = json.Marshal(value)
		return nil
	}

	literal := strings.TrimSpace(value)
	if literal == "null" && slices.Contains(schema.Types, "null") {
		schema.Default = json.RawMessage(literal)
		return nil
	}
	t := field.Type
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	var err error
	switch kind {
	case "boolean":
		if literal == "true" || literal == "false" {
			schema.Default = json.RawMessage(literal)
			return nil
		}
	case "integer":
		switch t.Kind() {
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			_, err = strconv.ParseUint(literal, 10, t.Bits())
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			_, err = strconv.ParseInt(literal, 10, t.Bits())
		default:
			_, err = strconv.ParseInt(literal, 10, 64)
		}
	case "number":
		bits := 64
		if t.Kind() == reflect.Float32 {
			bits = 32
		}
		_, err = strconv.ParseFloat(literal, bits)
	}
	if kind != "boolean" && err == nil && json.Valid([]byte(literal)) {
		schema.Default = json.RawMessage(literal)
		return nil
	}
	return fmt.Errorf("field %s: invalid %s default %q", field.Name, kind, value)
}

// jsonFieldName returns the JSON field name for a struct field,
// respecting the `json` tag.
func jsonFieldName(field reflect.StructField) string {
	tag := field.Tag.Get("json")
	if tag == "" {
		return field.Name
	}
	name, _, _ := strings.Cut(tag, ",")
	if name == "" {
		return field.Name
	}
	return name
}

func splitEnum(s string) []any {
	parts := strings.Split(s, ",")
	result := make([]any, len(parts))
	for i, p := range parts {
		result[i] = strings.TrimSpace(p)
	}
	return result
}
