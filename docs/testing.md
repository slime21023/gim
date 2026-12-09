# Testing

Because `gim` avoids global state and `gim.Exec` implements the same `gim.Handler` type, you can test commands both in-memory and as compiled binaries with the same test suite.

## In-Memory Unit Tests

Call your handler directly with a `gim.Request`. Every test is isolated and safe for `t.Parallel()`:

```go
func TestGreet(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	code := newApp()(context.Background(), gim.Request{
		Args:   []string{"greet", "-name=gim"},
		Stdout: &stdout,
	})

	if code != gim.ExitOK {
		t.Fatalf("code = %d, want %d", code, gim.ExitOK)
	}
	if stdout.String() != "hello, gim\n" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}
```

## Contract Testing with `gim.Exec`

`gim.Exec(bin)` wraps an external binary as a `gim.Handler`, forwarding `ctx`, `Args`, `Env`, and stdio streams and returning its POSIX exit code.

Write one contract helper and run it against both your in-memory handler and the compiled binary:

```go
func verifyCLI(t *testing.T, h gim.Handler) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := h(context.Background(), gim.Request{
		Args:   []string{"--help"},
		Stdout: &stdout,
		Stderr: &stderr,
	})

	if code != gim.ExitOK || stdout.Len() == 0 || stderr.Len() != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestContract(t *testing.T) {
	t.Run("in-memory", func(t *testing.T) {
		verifyCLI(t, newApp())
	})
	t.Run("binary", func(t *testing.T) {
		verifyCLI(t, gim.Exec("./bin/myapp"))
	})
}
```

## Testing Timeouts & Live Pipes

- **Timeouts**: pass `context.WithTimeout` to `gim.Exec(bin)(ctx, req)` to verify long-running commands terminate cleanly when canceled.
- **Live pipes**: connect `Request.Stdin` and `Request.Stdout` with `io.Pipe()` to assert line-by-line output arrives before `Stdin` closes.
