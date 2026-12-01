# genaischema

[![Go Reference](https://pkg.go.dev/badge/github.com/apstndb/genaischema.svg)](https://pkg.go.dev/github.com/apstndb/genaischema)

Generate [`genai.Schema`](https://pkg.go.dev/google.golang.org/genai#Schema) from struct tags powered by [swaggest/jsonschema-go](https://github.com/swaggest/jsonschema-go).

For numeric and Boolean fields, the `default` tag takes a JSON literal of the
field's type. Integer defaults use decimal integer literals. Generation checks
JSON syntax and the Go field's numeric parsing and overflow rules. Use schema
default validation to check constraints such as `minimum` and `maximum`.
Nullable numeric and Boolean fields accept `null`. String defaults are literal text.
