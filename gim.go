// Package gim provides a minimalist, zero-reflection, zero-dependency
// "CLI as a Function" micro-kernel for Go.
//
// Every CLI command is modeled as a pure [Handler] function that receives an
// explicit [Request] (arguments, environment, and I/O streams) and returns a
// POSIX exit code. Commands compose recursively with [Router], wrap
// cross-cutting behavior with [Chain] and [Middleware], run against the real
// OS process with [Run] or [Main], and execute external binaries symmetrically
// with [Exec] for contract testing.
package gim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Standard POSIX exit codes returned by Handlers.
const (
	// ExitOK indicates successful execution.
	ExitOK = 0
	// ExitError indicates a general runtime failure.
	ExitError = 1
	// ExitUsage indicates invalid CLI arguments, flags, or subcommand usage.
	ExitUsage = 2
)

// Request encapsulates the arguments, environment, and I/O streams for a
// single CLI invocation. Middlewares that modify Env should clone the map
// before mutating it to avoid affecting callers.
type Request struct {
	// Args holds command-line arguments excluding the program name (or the
	// remaining arguments after Router strips a matched subcommand).
	Args []string
	// Env holds process environment variables as key-value pairs.
	Env map[string]string
	// Stdin is the standard input stream.
	Stdin io.Reader
	// Stdout is the standard output stream.
	Stdout io.Writer
	// Stderr is the standard error stream.
	Stderr io.Writer
}

// Getenv returns the value of the environment variable named by key, or an
// empty string if the variable is not present or Env is nil.
func (r Request) Getenv(key string) string {
	if r.Env == nil {
		return ""
	}
	return r.Env[key]
}

// Normalize returns a copy of r with nil I/O streams replaced by safe defaults
// (an empty reader for Stdin and io.Discard for Stdout and Stderr).
func (r Request) Normalize() Request {
	if r.Stdin == nil {
		r.Stdin = strings.NewReader("")
	}
	if r.Stdout == nil {
		r.Stdout = io.Discard
	}
	if r.Stderr == nil {
		r.Stderr = io.Discard
	}
	return r
}

// Handler executes a CLI request and returns a POSIX exit code.
type Handler func(ctx context.Context, req Request) int

// ErrorHandler is a convenience variant of Handler that returns an error
// instead of an exit code. Use HandleErr to adapt it into a Handler.
type ErrorHandler func(ctx context.Context, req Request) error

// ExitCoder may be implemented by errors returned from an ErrorHandler to
// control the resulting POSIX exit code.
type ExitCoder interface {
	error
	ExitCode() int
}

// Middleware wraps a Handler with cross-cutting behavior such as panic
// recovery, timing, or global flag preprocessing.
type Middleware func(Handler) Handler

// Command describes a subcommand for routing and automatic help generation.
type Command struct {
	// Name is the subcommand token matched against req.Args[0].
	Name string
	// Summary is a concise one-line description rendered in help output.
	Summary string
	// Run executes the subcommand, which may itself be another Router.
	Run Handler
}

// Chain wraps h with mws in outside-in order, so the first middleware in mws
// executes first. Nil middlewares are ignored, and incoming requests are
// normalized so downstream handlers never observe nil I/O streams.
func Chain(h Handler, mws ...Middleware) Handler {
	for _, mw := range slices.Backward(mws) {
		if mw == nil {
			continue
		}
		h = mw(h)
	}
	return func(ctx context.Context, req Request) int {
		return h(ctx, req.Normalize())
	}
}

// HandleErr adapts an ErrorHandler into a Handler. If fn returns a non-nil
// error, HandleErr writes non-empty error messages to req.Stderr and returns
// its ExitCode (if it implements ExitCoder) or ExitError.
func HandleErr(fn ErrorHandler) Handler {
	return func(ctx context.Context, req Request) int {
		req = req.Normalize()
		err := fn(ctx, req)
		if err == nil {
			return ExitOK
		}
		code := ExitError
		if ec, ok := errors.AsType[ExitCoder](err); ok {
			code = ec.ExitCode()
		}
		if msg := err.Error(); msg != "" {
			return Fail(req.Stderr, code, "%s", msg)
		}
		return code
	}
}

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }
func (e *exitError) ExitCode() int { return e.code }

// Exit returns a silent ExitCoder carrying code. When returned from an
// ErrorHandler, HandleErr exits with code without writing to req.Stderr.
func Exit(code int) error {
	return &exitError{code: code}
}

// Errorf formats an error with fmt.Errorf and attaches a POSIX exit code so it
// satisfies ExitCoder when returned from an ErrorHandler.
func Errorf(code int, format string, args ...any) error {
	return &exitError{
		code: code,
		err:  fmt.Errorf(format, args...),
	}
}

// WithRecovery returns a Middleware that recovers from panics in downstream
// handlers, writes the panic value to req.Stderr, and returns ExitError.
func WithRecovery() Middleware {
	return func(next Handler) Handler {
		return func(ctx context.Context, req Request) (code int) {
			req = req.Normalize()
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(req.Stderr, "panic: %v\n", r)
					code = ExitError
				}
			}()
			return next(ctx, req)
		}
	}
}

// WithTiming returns a Middleware that measures the execution duration of the
// downstream handler and invokes fn with the elapsed time. If fn is nil, the
// middleware is a no-op.
func WithTiming(fn func(time.Duration)) Middleware {
	return func(next Handler) Handler {
		if fn == nil {
			return next
		}
		return func(ctx context.Context, req Request) int {
			start := time.Now()
			code := next(ctx, req)
			fn(time.Since(start))
			return code
		}
	}
}

// NewFlagSet returns a flag.FlagSet configured with flag.ContinueOnError and
// its output directed to req.Stderr (or io.Discard if req.Stderr is nil).
func NewFlagSet(name string, req Request) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(req.Normalize().Stderr)
	return fs
}

// ParseFlags parses req.Args using fs. When -h or --help is requested, usage
// output is routed to req.Stdout and ParseFlags returns (ExitOK, false). On a
// parse error, output is routed to req.Stderr and ParseFlags returns
// (ExitUsage, false). On success it returns (ExitOK, true).
func ParseFlags(fs *flag.FlagSet, req Request) (int, bool) {
	req = req.Normalize()
	var buf bytes.Buffer
	prev := fs.Output()
	fs.SetOutput(&buf)
	err := fs.Parse(req.Args)
	fs.SetOutput(prev)

	if err == nil {
		return ExitOK, true
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(req.Stdout, buf.String())
		return ExitOK, false
	}
	fmt.Fprint(req.Stderr, buf.String())
	return ExitUsage, false
}

// DecodeJSON decodes the next JSON-encoded value from r into dst.
func DecodeJSON(r io.Reader, dst any) error {
	if r == nil {
		return errors.New("gim: nil reader")
	}
	return json.NewDecoder(r).Decode(dst)
}

// WriteJSON writes the JSON encoding of v followed by a newline to w.
func WriteJSON(w io.Writer, v any) error {
	if w == nil {
		return errors.New("gim: nil writer")
	}
	return json.NewEncoder(w).Encode(v)
}

// Fail writes a formatted error message to w (ensuring a trailing newline) and
// returns code. If w is nil, it returns code without writing.
func Fail(w io.Writer, code int, format string, args ...any) int {
	if w == nil {
		return code
	}
	msg := fmt.Sprintf(format, args...)
	if !strings.HasSuffix(msg, "\n") {
		msg += "\n"
	}
	fmt.Fprint(w, msg)
	return code
}
