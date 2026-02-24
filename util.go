package genaischema

import "encoding/json"

func empty[T any]() T {
	var zero T
	return zero
}

func unmarshal[T any](b []byte) (T, error) {
	var v T
	err := json.Unmarshal(b, &v)
	return v, err
}
