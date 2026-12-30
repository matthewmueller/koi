# 0.5.1 / 2026-12-30

- fix: avoid panicking on unexpected validator errors and prefix missing HTML view errors with `koi:`

# 0.5.0 / 2026-12-19

- add: `Koi.Stream(handler)` wraps streaming handlers (`func(http.ResponseWriter, *Request[In]) error`) with input binding, validation, logging, and cleared server write deadlines without buffering or HTML/JSON `Accept` rejection. `*ResponseError` now implements `error` so handlers can return pre-write status errors like `&koi.ResponseError{Status: 404, Message: "not found"}`
- **BREAKING:** `validate` tag failures say what the field must be instead of `is invalid`, so a client can fix its input. `required` is unchanged, `uri` now says `must be a valid URI`, and a tag without a message, like `md5`, still says `is invalid`:
  ```sh
  # Kind string `json:"kind" validate:"oneof=note image"`, sent {"kind": "video"}
  # before: 422 {"error":"kind is invalid","fields":{"kind":["is invalid"]}}
  # after:  422 {"error":"kind must be note or image","fields":{"kind":["must be note or image"]}}

  # Slug string `json:"slug" validate:"min=3"`, sent {"slug": "ab"}
  # before: 422 {"error":"slug is invalid","fields":{"slug":["is invalid"]}}
  # after:  422 {"error":"slug must be at least 3 characters","fields":{"slug":["must be at least 3 characters"]}}
  ```

# 0.4.0 / 2026-11-26

- add: bind the standard mux's path values to the input by name, so `router.Handle("GET /boards/{id}", k.Wrap(show))` fills `Input.ID`. The path wins over a query value of the same name
- **BREAKING:** with the standard mux, a body field named like a path wildcard returns 400, like a body field named like a query key already does. `PUT /boards/{id}` with `{"id": "abc"}` used to ignore the path and now returns `duplicate request field "id"`
- **BREAKING:** JSON bodies with fields the input doesn't declare, like a misspelled `{"netwrking": {}}`, return 422 naming the field instead of being ignored. Set `k.AllowUnknownFields = true` for the old behavior. Query strings and forms still ignore unknown keys
- **BREAKING:** a JSON value of the wrong type returns 422 with a field error instead of 400 `Bad Request`:
  ```sh
  # {"networking": {"type": 5}}
  # before: 400 {"error":"Bad Request"}
  # after:  422 {"error":"networking.type can't be a number","fields":{"networking.type":["can't be a number"]}}
  ```
- **BREAKING:** malformed JSON, a bad URL escape, a malformed bracket key, a duplicate field and an unsupported media type keep their 400 or 415 status, but the response says what's wrong, like `invalid URL escape "%zz"`, instead of the status text. Other input errors still show only the status text, because they can describe the server
- **BREAKING:** error summaries show field names as they were sent instead of capitalizing them: `name is required`, not `Name is required`
- **BREAKING:** validation errors name fields the way decoding does. List items are `tags.1` instead of `tags[1]`, and an embedded struct's fields are named as its parent's, so `networking.type` instead of `Environment.networking.type`
- **BREAKING:** JSON bodies are decoded with `encoding/json/v2`. A body with duplicate fields, invalid UTF-8, or the wrong number of elements for a fixed-size array returns 400. Field names still match in any case, and now also ignore dashes and underscores, so `allowed-hosts` matches `allowed_hosts`
- **BREAKING:** a `time.Duration` field in a JSON body returns 500 instead of decoding from nanoseconds, because `encoding/json/v2` has no format for one. Responses have failed the same way since 0.1.5. Use a type that marshals itself:
  ```go
  type Wait time.Duration

  func (w Wait) MarshalText() ([]byte, error) { return []byte(time.Duration(w).String()), nil }

  func (w *Wait) UnmarshalText(text []byte) error {
  	d, err := time.ParseDuration(string(text))
  	*w = Wait(d)
  	return err
  }
  ```

# 0.3.1 / 2026-11-22

- add a license

# 0.3.0 / 2026-11-22

- add: `Route.Parent(route)` renders a route's view inside another route's view. For HTML requests, the parent's handler loads the props for its view while the page's handler runs:
  ```go
  layout := k.Wrap(loadNav).View("layout.html")
  router.Handle("GET /hello", k.Wrap(greet).View("hello.html").Parent(layout))
  ```
- add: the default renderer gives a parent's template a `{{slot}}` function that returns the HTML inside it
- fix: field errors returned by a controller, like `res.Error(koi.Invalid{…})`, are logged with the 422 that was sent instead of 500
- **BREAKING:** `Renderer.Render` takes a stack of views, outermost first and ending with the page, instead of one name and its data:
  ```go
  // before
  Render(ctx context.Context, w io.Writer, name string, data any) error
  // after
  Render(ctx context.Context, w io.Writer, views ...koi.View) error
  ```

# 0.2.0 / 2026-10-25

- add: decode bracket keys like `types[]=a&types[]=b` and `created_at[gte]=…` in queries and form bodies, as sent by the Anthropic SDKs, Rails and jQuery
- add: decode repeated `tags=a&tags=b`, or a single `tags=a`, into slice fields
- **BREAKING:** a query key now conflicts with a body field that shares its top-level name (e.g. `?tags.0=a` with `{"tags":[…]}`) and returns 400; previously the body silently won
- **BREAKING:** malformed bracket keys like `a[` or `a[][b]` return 400

# 0.1.5 / 2026-10-07

- switch to `encoding/json/v2` to support nil maps and arrays defaulting to `{}` and `[]`

# 0.1.4 / 2026-10-06

- validate outgoing structs as well with the `validate` tag or a `Validate() koi.Invalid` method; invalid response bodies return 500

# 0.1.3 / 2026-10-02

- send json to browsers if there's no view

# 0.1.2 / 2026-09-29

- limit body size, map 413/415, and fix validation and duplicate field names

# 0.1.1 / 2026-09-29

- add support for multipart uploads
- add a few tests
- skip reading and validating if the input is empty
- test that we support form maps

# 0.1.0 / 2026-09-18

- Large refactor of koi implementation

# 0.0.2 / 2025-08-31

- add custom validator implementation

# 0.0.1 / 2025-08-31

- change up the API

# 0.0.0 / 2019-12-20

- fix go mod and tests
- add failing test
- add failing test
- support content negotiation and better error codes
- switch Wrap to JSON to prep for changes in #5
- minor prepworkl
- update readme for v2
- full example in readme
- simplify koi package
- update readme
- remove validation, support unmarshalable types
- unroll
- one file
- add fish
- write function
- custom write function
- unwrap the results and errors. add tests for 400 errors
- add an example to the readme
- add middleware support
- add more commented out tests
- update readme
- add another example
- remove -v
- add a makefile
- usable version complete
- bug fixes, an example and a readme
- Initial commit
