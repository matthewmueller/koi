package koi

import (
	"encoding/json/v2"
	"net/http"
	"sort"
	"strings"
)

// Invalid contains client-facing field validation failures.
// Validators return nil when input is valid.
type Invalid map[string][]string

// ResponseError contains the safe data passed to a custom error view.
// Returning a *ResponseError from a handler sets the HTTP status, public
// message, and field errors on the error response.
type ResponseError struct {
	Status  int
	Message string
	Fields  Invalid
}

var _ error = (*ResponseError)(nil)

// Error returns the public error message, falling back to field errors or the
// HTTP status text.
func (r *ResponseError) Error() string {
	if r.Message != "" {
		return r.Message
	}
	if len(r.Fields) > 0 {
		return r.Fields.Error()
	}
	return r.StatusText()
}

func (r *ResponseError) StatusText() string {
	if r.Status == 0 {
		return http.StatusText(http.StatusInternalServerError)
	}
	return http.StatusText(r.Status)
}

var _ error = (Invalid)(nil)
var _ error = (*Invalid)(nil)

// Add appends a validation message for field.
func (e *Invalid) Add(field, message string) {
	if *e == nil {
		*e = Invalid{}
	}
	(*e)[field] = append((*e)[field], message)
}

// Error summarizes the invalid fields in sorted order.
func (e Invalid) Error() string {
	fields := make([]string, 0, len(e))
	for field := range e {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	if len(fields) == 0 {
		return "invalid fields"
	}
	messages := make([]string, 0, len(fields))
	for _, field := range fields {
		messages = append(messages, field+" "+joinList(e[field], "and"))
	}
	return strings.Join(messages, ". ")
}

// joinList writes a list as prose, like "a, b, and c".
func joinList(items []string, and string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " " + and + " " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + ", " + and + " " + items[len(items)-1]
	}
}

// MarshalJSON encodes the validation summary and field messages.
func (e Invalid) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Error  string              `json:"error"`
		Fields map[string][]string `json:"fields"`
	}{e.Error(), e})
}
