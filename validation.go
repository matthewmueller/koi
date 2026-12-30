package koi

import (
	"errors"
	"reflect"
	"regexp"
	"strings"

	"github.com/go-playground/locales/en"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	translations "github.com/go-playground/validator/v10/translations/en"
)

// Validator checks bound request input for client-facing field errors.
type Validator interface {
	// Validate receives a pointer to the bound input, which may itself be a
	// pointer. Return nil to allow the controller to run.
	Validate(any) Invalid
}

type inputValidator struct {
	validator *validator.Validate
	// messages holds the text for each failed tag, in one language.
	messages ut.Translator
}

var _ Validator = (*inputValidator)(nil)

func newValidator() Validator {
	v := validator.New(validator.WithRequiredStructEnabled())
	// An empty name falls back to the field name.
	v.RegisterTagNameFunc(fieldName)
	messages := ut.New(en.New()).GetFallback()
	// Fails only on a malformed message, which every test would hit.
	if err := registerEnglish(v, messages); err != nil {
		panic(err)
	}
	return &inputValidator{validator: v, messages: messages}
}

func (v *inputValidator) Validate(input any) Invalid {
	value := reflect.ValueOf(input)
	// Tag errors come first, followed by the input's own Validate errors.
	result := v.validateTags(value)
	for field, messages := range validateCustom(value) {
		for _, message := range messages {
			result.Add(field, message)
		}
	}
	return result
}

// validateTags follows pointers to a struct and checks its validate tags.
func (v *inputValidator) validateTags(value reflect.Value) Invalid {
	for value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	// Struct unwraps only one pointer, so pass the resolved struct.
	err := v.validator.Struct(value.Interface())
	if nil == err {
		return nil
	}
	errs, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok {
		return nil
	}
	var result Invalid
	for _, field := range errs {
		name := field.Namespace()
		if value.Type().Name() != "" {
			_, name, _ = strings.Cut(name, ".")
		}
		name = decodedName.Replace(name)
		result.Add(name, v.message(field))
	}
	return result
}

// validateCustom calls the first Validate method found while following
// pointers. Checking before dereferencing finds pointer receiver methods.
func validateCustom(value reflect.Value) Invalid {
	for value.Kind() == reflect.Pointer && !value.IsNil() {
		if custom, ok := reflect.TypeAssert[interface{ Validate() Invalid }](value); ok {
			return custom.Validate()
		}
		value = value.Elem()
	}
	return nil
}

// inline stands in for the name of an embedded struct. Decoders don't use that
// name: they read the struct's fields as its parent's. Other embedded types
// keep their name.
const inline = "\x00"

// decodedName rewrites the validator's name for a field into the one decoding
// uses, so a field has the same name in every error. Embedded structs are
// left out, and list items are allowed_hosts.1 instead of allowed_hosts[1].
var decodedName = strings.NewReplacer(inline+".", "", "."+inline, "", inline, "", "[", ".", "]", "")

// fieldName resolves a field's name the same way as binding in
// internal/request, so errors match the submitted keys: the form tag, then the
// json tag, then the field name. Returns an empty string for ignored fields.
func fieldName(field reflect.StructField) string {
	for _, key := range []string{"form", "json"} {
		tag, ok := field.Tag.Lookup(key)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			return ""
		}
		if name != "" {
			return name
		}
	}
	t := field.Type
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if field.Anonymous && t.Kind() == reflect.Struct {
		return inline
	}
	return field.Name
}

// message says what the field must be, without naming it.
func (v *inputValidator) message(field validator.FieldError) string {
	message := field.Translate(v.messages)
	// A tag with no message falls back to an error that names the input's Go type.
	if message == field.Error() {
		return "is invalid"
	}
	return strings.TrimPrefix(message, field.Field()+" ")
}

// registerEnglish starts from the validator's English messages, then applies
// koi's. Another language would start from its own package beside
// translations/en.
func registerEnglish(v *validator.Validate, messages ut.Translator) error {
	if err := translations.RegisterDefaultTranslations(v, messages); err != nil {
		return err
	}
	for key, text := range english {
		if err := messages.Add(key, text, true); err != nil {
			return err
		}
	}
	for tag, translate := range translators {
		// The text is already added, so there's nothing more to register.
		if err := v.RegisterTranslation(tag, messages, func(ut.Translator) error { return nil }, translate); err != nil {
			return err
		}
	}
	return nil
}

// english is koi's wording where the validator's reads poorly or is missing,
// by message key. {0} is the field and {1} the tag's parameter. A key with a
// suffix, like min-string, is the message for that tag on that kind of value.
var english = map[string]string{
	"required":             "{0} is required",
	"required_if":          "{0} is required",
	"required_unless":      "{0} is required",
	"required_with":        "{0} is required",
	"required_with_all":    "{0} is required",
	"required_without":     "{0} is required",
	"required_without_all": "{0} is required",

	"eq":    "{0} must be {1}",
	"ne":    "{0} can't be {1}",
	"oneof": "{0} must be {1}",

	"len-string": "{0} must be {1}",
	"min-string": "{0} must be at least {1}",
	"max-string": "{0} must be at most {1}",
	"lt-string":  "{0} must be fewer than {1}",
	"lte-string": "{0} must be at most {1}",
	"gt-string":  "{0} must be more than {1}",
	"gte-string": "{0} must be at least {1}",
	"lt-items":   "{0} must contain fewer than {1}",

	"lt-datetime":  "{0} must be in the past",
	"lte-datetime": "{0} can't be in the future",
	"gt-datetime":  "{0} must be in the future",
	"gte-datetime": "{0} can't be in the past",
	"datetime":     "{0} must be formatted like {1}",

	"contains":     "{0} must contain '{1}'",
	"containsany":  "{0} must contain at least one of '{1}'",
	"excludes":     "{0} can't contain '{1}'",
	"excludesall":  "{0} can't contain any of '{1}'",
	"excludesrune": "{0} can't contain '{1}'",

	"cidr":      "{0} must be a valid CIDR block",
	"cidrv4":    "{0} must be a valid IPv4 CIDR block",
	"cidrv6":    "{0} must be a valid IPv6 CIDR block",
	"mac":       "{0} must be a valid MAC address",
	"datauri":   "{0} must be a valid data URI",
	"latitude":  "{0} must be a valid latitude",
	"longitude": "{0} must be a valid longitude",
	"json":      "{0} must be valid JSON",
	"jwt":       "{0} must be a valid JWT",
	"lowercase": "{0} must be lowercase",
	"uppercase": "{0} must be uppercase",

	"http_url":         "{0} must be a valid URL",
	"https_url":        "{0} must be a valid HTTPS URL",
	"hostname":         "{0} must be a valid hostname",
	"hostname_rfc1123": "{0} must be a valid hostname",
	"hostname_port":    "{0} must be a valid host and port",
	"port":             "{0} must be a valid port",
	"semver":           "{0} must be a valid semantic version",
}

// translators fill in the message for tags the validator has no English for,
// and for ones whose parameter needs rewriting.
var translators = map[string]validator.TranslationFunc{
	"http_url":         plain,
	"https_url":        plain,
	"hostname":         plain,
	"hostname_rfc1123": plain,
	"hostname_port":    plain,
	"port":             plain,
	"semver":           plain,
	"oneof":            choices,
	"oneofci":          choices,
}

func plain(messages ut.Translator, field validator.FieldError) string {
	return fill(messages, field.Tag(), field, field.Param())
}

// choice matches one of a oneof tag's values, which are quoted when they
// contain a space.
var choice = regexp.MustCompile(`'[^']*'|\S+`)

// choices lists a oneof tag's values as prose, like "note or image".
func choices(messages ut.Translator, field validator.FieldError) string {
	values := choice.FindAllString(field.Param(), -1)
	for i, value := range values {
		values[i] = strings.Trim(value, "'")
	}
	return fill(messages, "oneof", field, joinList(values, "or"))
}

func fill(messages ut.Translator, key string, field validator.FieldError, param string) string {
	message, err := messages.T(key, field.Field(), param)
	if err != nil {
		// Reported as "is invalid".
		return field.Error()
	}
	return message
}
