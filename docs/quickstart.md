# Quick Start

## Install

Requires **Go 1.27+** with zero third-party dependencies:

```bash
go get github.com/slime21023/gim
```

## Your First CLI

Keep handlers as plain top-level functions and wire them together in `main`:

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

## Try It Out

```bash
# Automatic help output (writes to stdout, exit code 0)
$ go run . --help
Commands:
  greet  Print a greeting
  echo   Echo JSON from stdin

# Run a command with flags
$ go run . greet -name=gim
hello, gim

# Command-level flag help (writes to stdout, exit code 0)
$ go run . greet --help
Usage of greet:
  -name string
        who to greet (default "world")

# Pipe JSON through stdin
$ echo '{"ok":true}' | go run . echo
{"ok":true}
```
