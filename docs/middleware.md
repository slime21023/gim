# Middleware

A `Middleware` is `func(gim.Handler) gim.Handler`. Use `gim.Chain` to wrap handlers in **outside-in** order.

## Chaining Middleware

```go
app := gim.Chain(
	router,
	gim.WithRecovery(),          // Runs first (protects everything inside)
	gim.WithTiming(logDuration), // Measures router duration
)
```

- `nil` middlewares are skipped automatically.
- `Chain` normalizes `req` before running middlewares so `Stdin`, `Stdout`, and `Stderr` are never `nil`.

## Built-in Middleware

### `WithRecovery()`
Catches panics in downstream handlers, prints `panic: <value>` to `req.Stderr`, and returns `gim.ExitError` (`1`).

### `WithTiming(fn func(time.Duration))`
Measures how long the downstream handler takes and calls `fn` with the duration:

```go
logDuration := func(d time.Duration) {
	slog.Info("command completed", "duration", d)
}
```

## Global Flags Middleware

To accept global flags before a subcommand (such as `app -v ping`), parse them in a small middleware and store the result in `ctx`:

```go
type verboseKey struct{}

func withGlobalFlags(next gim.Handler) gim.Handler {
	return func(ctx context.Context, req gim.Request) int {
		fs := gim.NewFlagSet("app", req)
		verbose := fs.Bool("v", false, "enable verbose output")
		if code, ok := gim.ParseFlags(fs, req); !ok {
			return code
		}

		sub := req
		sub.Args = fs.Args()
		ctx = context.WithValue(ctx, verboseKey{}, *verbose)
		return next(ctx, sub)
	}
}
```

> **Tip**: If a middleware needs to modify `req.Env`, clone it first with `maps.Clone(req.Env)` so the caller's map is never mutated.
