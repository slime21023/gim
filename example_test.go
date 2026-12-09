package gim_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/slime21023/gim"
)

func ExampleRouter() {
	app := gim.Router(
		gim.Command{
			Name:    "greet",
			Summary: "Print a greeting",
			Run: func(ctx context.Context, req gim.Request) int {
				fs := gim.NewFlagSet(strings.Join(gim.CommandPath(ctx), " "), req)
				name := fs.String("name", "world", "who to greet")
				if code, ok := gim.ParseFlags(fs, req); !ok {
					return code
				}
				fmt.Fprintf(req.Stdout, "hello, %s\n", *name)
				return gim.ExitOK
			},
		},
	)

	var out bytes.Buffer
	code := app(context.Background(), gim.Request{
		Args:   []string{"greet", "-name=gim"},
		Stdout: &out,
	})
	fmt.Printf("exit=%d out=%s", code, out.String())
	// Output:
	// exit=0 out=hello, gim
}

func ExampleChain() {
	base := func(_ context.Context, _ gim.Request) int {
		panic("unexpected failure")
	}

	safe := gim.Chain(base, gim.WithRecovery())

	var stderr bytes.Buffer
	code := safe(context.Background(), gim.Request{Stderr: &stderr})
	fmt.Printf("exit=%d err=%s", code, stderr.String())
	// Output:
	// exit=1 err=panic: unexpected failure
}

func ExampleHandleErr() {
	app := gim.HandleErr(func(_ context.Context, req gim.Request) error {
		if len(req.Args) == 0 {
			return gim.Errorf(gim.ExitUsage, "missing required argument")
		}
		fmt.Fprintln(req.Stdout, req.Args[0])
		return nil
	})

	var stderr bytes.Buffer
	code := app(context.Background(), gim.Request{Stderr: &stderr})
	fmt.Printf("exit=%d err=%s", code, stderr.String())
	// Output:
	// exit=2 err=missing required argument
}

func Example_globalFlags() {
	type verboseKey struct{}

	withGlobalFlags := func(next gim.Handler) gim.Handler {
		return func(ctx context.Context, req gim.Request) int {
			fs := gim.NewFlagSet("app", req)
			verbose := fs.Bool("v", false, "enable verbose output")
			if code, ok := gim.ParseFlags(fs, req); !ok {
				return code
			}
			sub := req
			sub.Args = fs.Args()
			return next(context.WithValue(ctx, verboseKey{}, *verbose), sub)
		}
	}

	app := gim.Chain(
		gim.Router(
			gim.Command{
				Name:    "ping",
				Summary: "Check status",
				Run: func(ctx context.Context, req gim.Request) int {
					verbose, ok := ctx.Value(verboseKey{}).(bool)
					fmt.Fprintf(req.Stdout, "pong verbose=%v\n", ok && verbose)
					return gim.ExitOK
				},
			},
		),
		withGlobalFlags,
	)

	var out bytes.Buffer
	code := app(context.Background(), gim.Request{
		Args:   []string{"-v", "ping"},
		Stdout: &out,
	})
	fmt.Printf("exit=%d out=%s", code, out.String())
	// Output:
	// exit=0 out=pong verbose=true
}
