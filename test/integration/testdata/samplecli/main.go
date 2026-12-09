// Command samplecli is a standalone test binary built by the integration test
// suite to verify gim.Main, gim.Exec, streaming I/O, and middleware end-to-end.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/slime21023/gim"
)

func main() {
	gim.Main(newApp())
}

func newApp() gim.Handler {
	roleRouter := gim.Router(
		gim.Command{
			Name:    "list",
			Summary: "List assigned roles",
			Run:     gim.HandleErr(handleRoleList),
		},
	)

	userRouter := gim.Router(
		gim.Command{
			Name:    "role",
			Summary: "Manage user roles",
			Run:     roleRouter,
		},
	)

	root := gim.Router(
		gim.Command{Name: "user", Summary: "Manage users", Run: userRouter},
		gim.Command{Name: "filter", Summary: "Stream NDJSON lines and uppercase text", Run: gim.HandleErr(handleFilter)},
		gim.Command{Name: "block", Summary: "Block until canceled or timeout elapses", Run: handleBlock},
		gim.Command{Name: "panic", Summary: "Trigger an intentional panic", Run: handlePanic},
		gim.Command{Name: "inspect", Summary: "Echo args and GIM_TEST_TAG as JSON", Run: gim.HandleErr(handleInspect)},
	)

	return gim.Chain(root, gim.WithRecovery())
}

func handleRoleList(ctx context.Context, req gim.Request) error {
	fs := gim.NewFlagSet(strings.Join(gim.CommandPath(ctx), " "), req)
	format := fs.String("format", "text", "output format (text|json)")
	if code, ok := gim.ParseFlags(fs, req); !ok {
		return gim.Exit(code)
	}

	roles := []string{"admin", "viewer"}
	switch *format {
	case "text":
		fmt.Fprintln(req.Stdout, strings.Join(roles, ","))
		return nil
	case "json":
		return gim.WriteJSON(req.Stdout, roles)
	default:
		return gim.Errorf(gim.ExitUsage, "unsupported format: %s", *format)
	}
}

func handleFilter(_ context.Context, req gim.Request) error {
	type record struct {
		Text string `json:"text"`
	}

	scanner := bufio.NewScanner(req.Stdin)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec record
		if err := json.Unmarshal(line, &rec); err != nil {
			return fmt.Errorf("invalid json: %w", err)
		}
		rec.Text = strings.ToUpper(rec.Text)
		if err := gim.WriteJSON(req.Stdout, rec); err != nil {
			return fmt.Errorf("write json: %w", err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	return nil
}

func handleBlock(ctx context.Context, req gim.Request) int {
	fs := gim.NewFlagSet(strings.Join(gim.CommandPath(ctx), " "), req)
	wait := fs.Duration("wait", 10*time.Second, "duration to wait")
	if code, ok := gim.ParseFlags(fs, req); !ok {
		return code
	}

	timer := time.NewTimer(*wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return gim.ExitError
	case <-timer.C:
		fmt.Fprintln(req.Stdout, "completed")
		return gim.ExitOK
	}
}

func handlePanic(_ context.Context, _ gim.Request) int {
	panic("simulated crash")
}

func handleInspect(_ context.Context, req gim.Request) error {
	out := struct {
		Args []string `json:"args"`
		Tag  string   `json:"tag"`
	}{
		Args: req.Args,
		Tag:  req.Getenv("GIM_TEST_TAG"),
	}
	return gim.WriteJSON(req.Stdout, out)
}
