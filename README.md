# gim

[![CI](https://github.com/slime21023/gim/actions/workflows/ci.yml/badge.svg)](https://github.com/slime21023/gim/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/slime21023/gim.svg)](https://pkg.go.dev/github.com/slime21023/gim)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`gim` is a lightweight, idiomatic, and composable **"CLI as a Function"** micro-kernel for Go.

Inspired by `http4k` and Go's `net/http`, `gim` models every CLI command as a plain `Handler` function with explicit arguments, environment, and I/O streams—no global state, no reflection, and zero third-party dependencies.

## Features

- **Zero dependencies** — pure Go standard library (`Go 1.27+`).
- **Zero magic** — no reflection, struct tags, or code generation.
- **Simple routing** — `Router` returns a `Handler`, with automatic `--help` and nested `Usage:` paths.
- **Composable middleware** — `Chain` wraps panic recovery, timing, and global flags in plain Go.
- **Streaming first** — `Stdin`, `Stdout`, and `Stderr` are standard `io.Reader` / `io.Writer` with zero internal buffering.
- **Symmetric testing** — run the same contract tests in-memory and against compiled binaries via `gim.Exec`.

## Install

```bash
go get github.com/slime21023/gim
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"

	"github.com/slime21023/gim"
)

func handleGreet(_ context.Context, req gim.Request) error {
	fs := gim.NewFlagSet("greet", req)
	name := fs.String("name", "world", "who to greet")
	if code, ok := gim.ParseFlags(fs, req); !ok {
		return gim.Exit(code)
	}

	fmt.Fprintf(req.Stdout, "hello, %s\n", *name)
	return nil
}

func handleEcho(_ context.Context, req gim.Request) error {
	var data map[string]any
	if err := gim.DecodeJSON(req.Stdin, &data); err != nil {
		return gim.Errorf(gim.ExitUsage, "invalid json: %w", err)
	}

	return gim.WriteJSON(req.Stdout, data)
}

func main() {
	router := gim.Router(
		gim.Command{Name: "greet", Summary: "Print a greeting", Run: gim.HandleErr(handleGreet)},
		gim.Command{Name: "echo", Summary: "Echo JSON from stdin", Run: gim.HandleErr(handleEcho)},
	)

	app := gim.Chain(router, gim.WithRecovery())
	gim.Main(app)
}
```

## Global Flags Middleware

Parse flags placed before subcommands (e.g. `app -v greet`) in a thin middleware and pass values via `context.Context`:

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

## Symmetric Testing (In-Memory & `os/exec`)

`Router`, `Chain`, `HandleErr`, and `Exec` normalize nil I/O streams automatically, so tests only populate the fields they assert on. Because `gim.Exec(bin)` returns a `gim.Handler`, one contract test suite can verify both your in-memory handler and the compiled binary:

```go
func verifyCLI(t *testing.T, h gim.Handler) {
	t.Helper()

	var stdout bytes.Buffer
	code := h(context.Background(), gim.Request{
		Args:   []string{"greet", "-name=gim"},
		Stdout: &stdout,
	})
	if code != gim.ExitOK || stdout.String() != "hello, gim\n" {
		t.Fatalf("unexpected result: code=%d stdout=%q", code, stdout.String())
	}
}
```

## API Overview

| Category | Symbols | Description |
| :--- | :--- | :--- |
| **Exit Codes** | `ExitOK` (`0`), `ExitError` (`1`), `ExitUsage` (`2`) | Standard POSIX exit code constants |
| **Request** | `Request.Getenv(key)`, `Request.Normalize()` | Safe env lookup and nil-stream normalization |
| **Composition** | `Chain(h, mws...)`, `Router(cmds...)`, `CommandPath(ctx)` | Outside-in middleware, subcommand routing, and matched path lookup |
| **Error Adaptation** | `HandleErr(fn)`, `Errorf(code, ...)`, `Exit(code)`, `ExitCoder` | Idiomatic `return err` handlers with exit code control |
| **Middleware** | `WithRecovery()`, `WithTiming(fn)` | Panic recovery and execution timing |
| **Flags & I/O** | `NewFlagSet`, `ParseFlags`, `DecodeJSON`, `WriteJSON`, `Fail` | Flag parsing (`--help` to `Stdout`, errors to `Stderr`) and JSON/error helpers |
| **Adapters** | `Run(ctx, h)`, `Main(h)`, `Exec(bin)` | OS process entrypoint (`SIGINT`/`SIGTERM`) and external binary execution |

## Documentation & Development

Tooling is managed with [mise.toml](mise.toml) and linted with [.golangci.yml](.golangci.yml):

```bash
mise install
mise run check            # Format check, lint, and unit tests
mise run test:integration # End-to-end tests against a compiled binary
mise run check:all        # All checks including integration tests
mise run docs:serve       # Preview Docsify documentation at http://localhost:3000
```

## License

Released under the [MIT License](LICENSE).
