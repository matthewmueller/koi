package koi_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matryer/is"
	"github.com/matthewmueller/koi"
)

func TestValidationPointerInput(t *testing.T) {
	is := is.New(t)
	type input struct {
		Email string `json:"email" validate:"required,email"`
	}
	called := false
	route := koi.New().Wrap(func(req *koi.Request[*input]) (res koi.Response[koi.Empty]) {
		called = true
		is.Equal(req.Input.Email, "matt@example.com")
		return res
	})
	req := httptest.NewRequest("POST", "/users", strings.NewReader(`{"email":"matt@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	route.ServeHTTP(w, req)
	is.Equal(w.Code, 204)
	is.True(called)

	called = false
	req = httptest.NewRequest("POST", "/users", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	route.ServeHTTP(w, req)
	is.Equal(w.Code, 422)
	is.True(!called)
	is.Equal(w.Body.String(), "{\"error\":\"email is required\",\"fields\":{\"email\":[\"is required\"]}}\n")
}

func TestValidationFields(t *testing.T) {
	is := is.New(t)
	type address struct {
		Email string `json:"email" validate:"required,email"`
	}
	type input struct {
		Name    string  `form:"name" validate:"required"`
		Address address `json:"address"`
	}
	err := koi.New().Validator.Validate(&input{})
	is.True(err != nil)
	is.Equal(err["name"], []string{"is required"})
	is.Equal(err["address.email"], []string{"is required"})
}

func TestInvalidAdd(t *testing.T) {
	is := is.New(t)
	var err koi.Invalid
	err.Add("email", "is required")
	err.Add("email", "must be unique")
	is.Equal(err["email"], []string{"is required", "must be unique"})
	is.Equal(err.Error(), "email is required and must be unique")
}

func TestInvalidError(t *testing.T) {
	is := is.New(t)
	invalid := koi.Invalid{
		"name":  {"is required"},
		"email": {"is required", "must be unique"},
	}
	is.Equal(invalid.Error(), "email is required and must be unique. name is required")
	invalid["email"] = append(invalid["email"], "must contain more than 3 characters")
	is.Equal(invalid.Error(), "email is required, must be unique, and must contain more than 3 characters. name is required")
}

type Environment struct {
	Hosts  []string          `json:"hosts" validate:"dive,hostname"`
	Labels map[string]string `json:"labels" validate:"dive,min=2"`
}

type Placement struct {
	Region string `json:"region" validate:"required"`
}

type Slug string

func TestValidationNames(t *testing.T) {
	is := is.New(t)
	type input struct {
		Environment
		Placement `json:"placement"`
		Slug      `validate:"required"`
	}
	// Fields are named the way decoding names them: an embedded struct is
	// left out unless it has a name of its own, and items go by index or key.
	// Other embedded types keep their name.
	err := koi.New().Validator.Validate(&input{
		Hosts:  []string{"a.com", "not a host"},
		Labels: map[string]string{"tier": "x"},
	})
	is.Equal(err, koi.Invalid{
		"hosts.1":          {"must be a valid hostname"},
		"labels.tier":      {"must be at least 2 characters"},
		"placement.region": {"is required"},
		"Slug":             {"is required"},
	})
}

func TestValidationMessages(t *testing.T) {
	is := is.New(t)
	type input struct {
		Name  string   `json:"name" validate:"required"`
		Kind  string   `json:"kind" validate:"oneof=note image"`
		Color string   `json:"color" validate:"oneof='light red' 'dark blue' green"`
		Code  string   `json:"code" validate:"len=1"`
		Slug  string   `json:"slug" validate:"min=3"`
		Limit int      `json:"limit" validate:"max=1000"`
		Tags  []string `json:"tags" validate:"min=1"`
		Day   string   `json:"day" validate:"datetime=2006-01-02"`
		Email string   `json:"email" validate:"email"`
		Site  string   `json:"site" validate:"http_url"`
		Hash  string   `json:"hash" validate:"md5"`
	}
	// Messages say what the field must be, so a client can fix it. A tag
	// without a message is only invalid.
	err := koi.New().Validator.Validate(&input{
		Kind: "video", Color: "pink", Code: "ab", Slug: "ab", Limit: 5000, Day: "today", Email: "matt", Site: "example", Hash: "abc",
	})
	is.Equal(err, koi.Invalid{
		"name":  {"is required"},
		"kind":  {"must be note or image"},
		"color": {"must be light red, dark blue, or green"},
		"code":  {"must be 1 character"},
		"slug":  {"must be at least 3 characters"},
		"limit": {"must be 1,000 or less"},
		"tags":  {"must contain at least 1 item"},
		"day":   {"must be formatted like 2006-01-02"},
		"email": {"must be a valid email address"},
		"site":  {"must be a valid URL"},
		"hash":  {"is invalid"},
	})
}

func TestValidationAnonymous(t *testing.T) {
	is := is.New(t)
	err := koi.New().Validator.Validate(&struct {
		Name string `json:"name" validate:"required"`
	}{})
	is.True(err != nil)
	is.Equal(err["name"], []string{"is required"})
}

func TestValidationScalars(t *testing.T) {
	is := is.New(t)
	validator := koi.New().Validator
	err := validator.Validate("hello")
	is.True(err == nil)
	err = validator.Validate([]byte("hello"))
	is.True(err == nil)
	err = validator.Validate(nil)
	is.True(err == nil)
}

type customValidation struct {
	err koi.Invalid
}

func (v *customValidation) Validate() koi.Invalid { return v.err }

func TestValidationCustom(t *testing.T) {
	is := is.New(t)
	validator := koi.New().Validator
	var invalid koi.Invalid
	invalid.Add("name", "is already taken")
	err := validator.Validate(&customValidation{err: invalid})
	is.Equal(err["name"], []string{"is already taken"})
	err = validator.Validate(&customValidation{})
	is.True(err == nil)
}

type customValidator struct{}

var _ koi.Validator = (*customValidator)(nil)

func (v *customValidator) Validate(value any) koi.Invalid {
	input, ok := value.(*customValidatorInput)
	if !ok || input.Name != "matt" {
		return nil
	}
	var invalid koi.Invalid
	invalid.Add("name", "is already taken")
	return invalid
}

type customValidatorInput struct {
	Name string `json:"name"`
}

func TestValidatorOverride(t *testing.T) {
	is := is.New(t)
	k := koi.New()
	k.Validator = &customValidator{}
	called := 0
	route := k.Wrap(func(req *koi.Request[customValidatorInput]) (res koi.Response[koi.Empty]) {
		called++
		is.Equal(req.Input.Name, "jane")
		return res
	})
	req := httptest.NewRequest("POST", "/users", strings.NewReader(`{"name":"jane"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	route.ServeHTTP(w, req)
	is.Equal(w.Code, 204)
	is.Equal(called, 1)

	req = httptest.NewRequest("POST", "/users", strings.NewReader(`{"name":"matt"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	route.ServeHTTP(w, req)
	is.Equal(w.Code, 422)
	is.Equal(called, 1)
	is.Equal(w.Body.String(), "{\"error\":\"name is already taken\",\"fields\":{\"name\":[\"is already taken\"]}}\n")
}

type mergedValidation struct {
	Name  string `json:"name" validate:"required"`
	Email string `json:"email"`
}

func (v *mergedValidation) Validate() koi.Invalid {
	var invalid koi.Invalid
	invalid.Add("name", "is already taken")
	invalid.Add("email", "is already taken")
	return invalid
}

func TestValidationMerged(t *testing.T) {
	is := is.New(t)
	err := koi.New().Validator.Validate(&mergedValidation{})
	is.Equal(err["name"], []string{"is required", "is already taken"})
	is.Equal(err["email"], []string{"is already taken"})
}

func TestValidationFormName(t *testing.T) {
	is := is.New(t)
	type input struct {
		Page int `form:"page_number" json:"page" validate:"required"`
	}
	err := koi.New().Validator.Validate(&input{})
	is.Equal(err["page_number"], []string{"is required"})
}
