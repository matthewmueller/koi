// Package koi provides typed HTTP controllers and negotiated responses.
package koi

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/matthewmueller/koi/internal/request"
)

// Empty represents a request or response with no data.
type Empty struct{}

// Handler chooses an outcome; Koi handles its HTTP representation.
type Handler[In, Out any] func(*Request[In]) Response[Out]

// StreamHandler writes its own HTTP response after Koi binds and validates the
// request input. Returning an error before writing sends a Koi error response;
// returning an error after writing logs it without altering the response.
type StreamHandler[In any] func(http.ResponseWriter, *Request[In]) error

// Koi configures routes. Configure its fields before serving requests.
type Koi struct {
	// Renderer renders HTML bodies. New supplies a renderer that parses template files by name.
	// A nil Renderer causes HTML body rendering to fail with 500.
	Renderer Renderer
	// Validator checks bound input before the controller runs and response
	// bodies before they are sent. New supplies tag validation and the
	// value’s Validate method, if present, and merges their field errors.
	Validator Validator
	// MaxBodySize limits the request body bytes read while binding input.
	// Larger bodies are rejected with 413. New sets it to 10MB; zero or
	// negative disables the limit.
	MaxBodySize int64
	// AllowUnknownFields ignores fields in a JSON request body that the input
	// doesn't declare. It defaults to false, which rejects them with a 422
	// that names the field, so a misspelled field isn't silently dropped.
	// Query strings and forms always ignore unknown keys, since they carry
	// values meant for others, like a CSRF token.
	AllowUnknownFields bool
	// Debug exposes underlying error messages in responses. It defaults to false.
	Debug bool
	// Log records method, path, status, duration, and underlying errors.
	// New configures a discard logger. Replace it to enable request logging.
	// Successes use Info, 409 uses Warn, other 4xx responses use Debug, and
	// 5xx responses use Error.
	Log *slog.Logger
}

// defaultMaxBodySize is the request body limit configured by New.
const defaultMaxBodySize = 10 << 20

// New creates a dispatcher with HTML templates, validation, a 10MB body limit,
// and a discard logger.
func New() *Koi {
	return &Koi{
		Renderer:    &htmlTemplate{},
		Validator:   newValidator(),
		MaxBodySize: defaultMaxBodySize,
		Log:         slog.New(slog.DiscardHandler),
	}
}

// Wrap a koi handler as an http.Handler. It unmarshals input, validates it, and
// negotiates the response.
func (k *Koi) Wrap[In, Out any](handler Handler[In, Out]) *Route[Out] {
	return &Route[Out]{k: k, handle: func(w http.ResponseWriter, r *http.Request) (res Response[Out]) {
		req := &Request[In]{Request: r}
		if status, message, err := k.bind(w, r, &req.Input); err != nil {
			res = res.Status(status).Error(err)
			if message != "" {
				res = res.Message("%s", message)
			}
			return res
		}
		return handler(req)
	}}
}

// Stream wraps a streaming handler as an http.Handler. It binds and validates
// input, clears any server write deadline, and logs the request. Unlike Wrap,
// it does not negotiate Accept or buffer the response.
func (k *Koi) Stream[In any](handler StreamHandler[In]) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		status, err := k.serveStream(w, r, handler)
		k.log(r, status, time.Since(started), err)
	})
}

func (k *Koi) serveStream[In any](w http.ResponseWriter, r *http.Request, handler StreamHandler[In]) (int, error) {
	req := &Request[In]{Request: r}
	asHTML, _ := negotiate(r.Header.Get("Accept"))

	if status, message, err := k.bind(w, r, &req.Input); err != nil {
		page := k.errorResponse(status, err, message)
		k.writeError(w, r, asHTML, "", page)
		return page.Status, err
	}

	// Clear any server WriteTimeout so long-lived streams aren't cut off.
	// Writers that don't support deadlines return http.ErrNotSupported.
	http.NewResponseController(w).SetWriteDeadline(time.Time{})

	sw := &statusWriter{ResponseWriter: w}
	if err := handler(sw, req); err != nil {
		if !sw.written {
			page := k.errorResponse(0, err, "")
			k.writeError(w, r, asHTML, "", page)
			return page.Status, err
		}
		// A client closing the connection mid-stream is a normal end to a stream.
		if r.Context().Err() != nil && errors.Is(err, context.Canceled) {
			return sw.status, nil
		}
		return sw.status, err
	}
	if !sw.written {
		return http.StatusOK, nil
	}
	return sw.status, nil
}

// bind decodes and validates input from the request. A nil error means input
// is ready for the controller.
func (k *Koi) bind[In any](w http.ResponseWriter, r *http.Request, input *In) (status int, message string, err error) {
	// Skip reading and validating if the input is empty
	if _, ok := any(*input).(Empty); ok {
		return 0, "", nil
	}

	// Read and validate the input
	if k.MaxBodySize > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, k.MaxBodySize)
	}
	if err := request.Unmarshal(r, input, json.RejectUnknownMembers(!k.AllowUnknownFields)); err != nil {
		// A type that decodes itself can return field errors of its own.
		if _, ok := invalidFields(err); ok {
			return 0, "", err
		}
		status, field, message := request.Describe(err)
		if field != "" {
			// Keep the decoder's error for the log.
			return status, "", fmt.Errorf("%w: %w", Invalid{field: {message}}, err)
		}
		return status, message, err
	}
	if invalid := k.Validator.Validate(input); invalid != nil {
		return http.StatusUnprocessableEntity, "", invalid
	}
	return 0, "", nil
}

// statusWriter tracks whether headers were committed and which status was
// written so Stream knows whether an error can still become an error response.
type statusWriter struct {
	http.ResponseWriter
	status  int
	written bool
}

var (
	_ http.Flusher  = (*statusWriter)(nil)
	_ http.Hijacker = (*statusWriter)(nil)
)

func (w *statusWriter) WriteHeader(code int) {
	// 1xx responses other than 101 Switching Protocols are interim and don't
	// finalize the response status.
	if !w.written && (code < 100 || code > 199 || code == http.StatusSwitchingProtocols) {
		w.status = code
		w.written = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.written {
		w.status = http.StatusOK
		w.written = true
	}
	return w.ResponseWriter.Write(p)
}

// FlushError intercepts http.ResponseController.Flush so flushing headers
// before writing marks the response as committed while preserving errors.
func (w *statusWriter) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if !errors.Is(err, http.ErrNotSupported) && !w.written {
		w.status = http.StatusOK
		w.written = true
	}
	return err
}

// Flush implements http.Flusher for callers that type-assert w directly.
func (w *statusWriter) Flush() {
	w.FlushError()
}

// Hijack intercepts connection hijacking so errors after an upgrade (such as
// WebSockets) don't attempt to write an HTTP error response.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil && !w.written {
		w.status = http.StatusSwitchingProtocols
		w.written = true
	}
	return conn, rw, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
