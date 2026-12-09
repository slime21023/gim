package gim

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

type commandPathKey struct{}

// CommandPath returns the matched subcommand path recorded in ctx by Router,
// or nil if no subcommand has been dispatched.
func CommandPath(ctx context.Context) []string {
	path, ok := ctx.Value(commandPathKey{}).([]string)
	if !ok || len(path) == 0 {
		return nil
	}
	return slices.Clone(path)
}

func appendCommandPath(ctx context.Context, name string) context.Context {
	prev := CommandPath(ctx)
	next := make([]string, len(prev)+1)
	copy(next, prev)
	next[len(prev)] = name
	return context.WithValue(ctx, commandPathKey{}, next)
}

// Router returns a Handler that dispatches to subcommands by their first
// argument and automatically renders aligned help output for empty arguments,
// -h, --help, and help. Incoming requests are normalized before dispatch, and
// matched subcommand names are appended to CommandPath(ctx).
func Router(cmds ...Command) Handler {
	ordered := slices.Clone(cmds)
	index := make(map[string]Command, len(ordered))
	for _, cmd := range ordered {
		if cmd.Name != "" {
			index[cmd.Name] = cmd
		}
	}

	return func(ctx context.Context, req Request) int {
		req = req.Normalize()
		path := CommandPath(ctx)

		if len(req.Args) == 0 {
			writeHelp(req.Stdout, path, ordered)
			return ExitOK
		}

		name := req.Args[0]
		switch name {
		case "-h", "--help":
			writeHelp(req.Stdout, path, ordered)
			return ExitOK
		case "help":
			return dispatchHelp(ctx, req, path, ordered, index)
		}

		cmd, ok := index[name]
		if !ok || cmd.Run == nil {
			writeUnknownCommand(req.Stderr, path, name, ordered)
			return ExitUsage
		}

		sub := req
		sub.Args = req.Args[1:]
		return cmd.Run(appendCommandPath(ctx, name), sub)
	}
}

func dispatchHelp(ctx context.Context, req Request, path []string, ordered []Command, index map[string]Command) int {
	if len(req.Args) == 1 {
		writeHelp(req.Stdout, path, ordered)
		return ExitOK
	}

	target := req.Args[1]
	cmd, ok := index[target]
	if !ok || cmd.Run == nil {
		writeUnknownCommand(req.Stderr, path, target, ordered)
		return ExitUsage
	}

	sub := req
	if len(req.Args) == 2 {
		sub.Args = []string{"--help"}
	} else {
		sub.Args = append([]string{"help"}, req.Args[2:]...)
	}
	return cmd.Run(appendCommandPath(ctx, target), sub)
}

func writeUnknownCommand(w io.Writer, path []string, name string, cmds []Command) {
	fmt.Fprintf(w, "unknown command: %s\n\n", name)
	writeHelp(w, path, cmds)
}

func writeHelp(w io.Writer, path []string, cmds []Command) {
	if len(path) > 0 {
		fmt.Fprintf(w, "Usage: %s <command>\n\n", strings.Join(path, " "))
	}
	fmt.Fprintln(w, "Commands:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, cmd := range cmds {
		if cmd.Summary == "" {
			fmt.Fprintf(tw, "  %s\n", cmd.Name)
			continue
		}
		fmt.Fprintf(tw, "  %s\t%s\n", cmd.Name, cmd.Summary)
	}
	if err := tw.Flush(); err != nil {
		fmt.Fprintf(w, "gim: flush help: %v\n", err)
	}
}
