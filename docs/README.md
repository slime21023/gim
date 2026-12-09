# gim

`gim` is a lightweight, idiomatic, and composable **"CLI as a Function"** micro-kernel for Go.

Inspired by `http4k` and Go's `net/http`, `gim` models every CLI command as a plain `Handler` function with explicit arguments, environment, and I/O streams—no global state, no reflection, and zero external dependencies.

## Features

- **Zero dependencies** — pure Go standard library (`Go 1.27+`).
- **Zero magic** — no reflection, struct tags, or code generation.
- **Simple routing** — `Router` returns a `Handler`, with automatic `--help` output.
- **Composable middleware** — `Chain` wraps panic recovery, timing, and global flags in plain Go.
- **Streaming first** — `Stdin`, `Stdout`, and `Stderr` are standard `io.Reader` / `io.Writer`.
- **Symmetric testing** — run the same tests in-memory and against compiled binaries via `gim.Exec`.

## Install

```bash
go get github.com/slime21023/gim
```

## Minimal Example

```go
package main

import (
	"context"
	"fmt"

	"github.com/slime21023/gim"
)

func handlePing(_ context.Context, req gim.Request) int {
	fmt.Fprintln(req.Stdout, "pong")
	return gim.ExitOK
}

func main() {
	router := gim.Router(
		gim.Command{Name: "ping", Summary: "Check service health", Run: handlePing},
	)

	app := gim.Chain(router, gim.WithRecovery())
	gim.Main(app)
}
```

## Core Types

```go
type Request struct {
	Args   []string
	Env    map[string]string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

type Handler func(ctx context.Context, req Request) int
type ErrorHandler func(ctx context.Context, req Request) error
type Middleware func(Handler) Handler

type Command struct {
	Name    string
	Summary string
	Run     Handler
}
```

> Next: follow the [Quick Start](quickstart.md) to add flags, errors, and subcommands.
