# API Reference

Full GoDoc is available at [pkg.go.dev/github.com/slime21023/gim](https://pkg.go.dev/github.com/slime21023/gim) or locally via `go doc -all .`.

## Exit Codes

| Constant | Value | Meaning |
| :--- | :---: | :--- |
| `ExitOK` | `0` | Successful execution (including `-h` / `--help`) |
| `ExitError` | `1` | General runtime failure or recovered panic |
| `ExitUsage` | `2` | Invalid arguments, flag parse error, or unknown subcommand |

## Core Types

| Type | Definition | Description |
| :--- | :--- | :--- |
| `Request` | `struct { Args []string; Env map[string]string; Stdin io.Reader; Stdout, Stderr io.Writer }` | Encapsulates arguments, environment, and I/O streams for a single invocation |
| `Handler` | `func(ctx context.Context, req Request) int` | Core execution abstraction returning a POSIX exit code |
| `ErrorHandler` | `func(ctx context.Context, req Request) error` | Convenience handler returning an `error`, adapted with `HandleErr` |
| `ExitCoder` | `interface { error; ExitCode() int }` | Optional interface for errors specifying a custom exit code |
| `Middleware` | `func(Handler) Handler` | Wraps a `Handler` with cross-cutting behavior |
| `Command` | `struct { Name, Summary string; Run Handler }` | Subcommand metadata and handler used by `Router` |

## Request Methods

| Method | Description |
| :--- | :--- |
| `(r Request) Getenv(key string) string` | Returns the value for `key`, or `""` if missing or `Env` is `nil` |
| `(r Request) Normalize() Request` | Returns a copy with `nil` streams replaced by an empty reader / `io.Discard` |

## Composition & Routing

| Function | Description |
| :--- | :--- |
| `Chain(h Handler, mws ...Middleware) Handler` | Wraps `h` outside-in (ignores `nil` middlewares, normalizes incoming `Request`) |
| `Router(cmds ...Command) Handler` | Dispatches subcommands and renders aligned help with nested `Usage:` paths |
| `CommandPath(ctx context.Context) []string` | Returns a copy of the matched subcommand path recorded in `ctx` |

## Errors & Built-in Middleware

| Function | Description |
| :--- | :--- |
| `HandleErr(fn ErrorHandler) Handler` | Adapts `ErrorHandler` to `Handler`; writes non-empty errors to `Stderr` |
| `Errorf(code int, format string, args ...any) error` | Formats an error with `fmt.Errorf` (supports `%w`) and attaches `code` |
| `Exit(code int) error` | Returns a silent `ExitCoder` that exits with `code` without writing to `Stderr` |
| `WithRecovery() Middleware` | Recovers from panics, writes to `Stderr`, and returns `ExitError` |
| `WithTiming(fn func(time.Duration)) Middleware` | Measures downstream execution duration and invokes `fn` |

## Flags & I/O Helpers

| Function | Description |
| :--- | :--- |
| `NewFlagSet(name string, req Request) *flag.FlagSet` | Creates a `flag.ContinueOnError` FlagSet with output directed to `req.Stderr` |
| `ParseFlags(fs *flag.FlagSet, req Request) (int, bool)` | Parses `req.Args`; routes `--help` to `Stdout` (`ExitOK`) and errors to `Stderr` (`ExitUsage`) |
| `DecodeJSON(r io.Reader, dst any) error` | Decodes the next JSON value from `r` into `dst` |
| `WriteJSON(w io.Writer, v any) error` | Encodes `v` as a single newline-delimited JSON line to `w` |
| `Fail(w io.Writer, code int, format string, args ...any) int` | Formats and writes an error message to `w` (ensuring a trailing newline) and returns `code` |

## Process & Subprocess Adapters

| Function | Description |
| :--- | :--- |
| `Run(ctx context.Context, h Handler) int` | Executes `h` against the current OS process args, env, and stdio |
| `Main(h Handler)` | Runs `h` with a context canceled on `SIGINT`/`SIGTERM`, then calls `os.Exit` |
| `Exec(bin string) Handler` | Runs an external binary as a `Handler`, forwarding `ctx`, `Args`, `Env`, and stdio |
