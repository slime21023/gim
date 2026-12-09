# Flags & Errors

`gim` uses Go's standard `flag` package by default and provides small helpers so flag parsing and error handling stay flat and readable.

## Parsing Flags

Create a flag set with `gim.NewFlagSet` and parse it with `gim.ParseFlags`:

```go
func handleDeploy(_ context.Context, req gim.Request) error {
	fs := gim.NewFlagSet("deploy", req)
	force := fs.Bool("force", false, "force deployment")
	if code, ok := gim.ParseFlags(fs, req); !ok {
		return gim.Exit(code)
	}

	if fs.NArg() != 1 {
		return gim.Errorf(gim.ExitUsage, "usage: deploy [-force] <service>")
	}

	return deployService(fs.Arg(0), *force)
}
```

`ParseFlags(fs, req)` handles all three outcomes consistently:
- **Valid flags** → returns `(ExitOK, true)`.
- **`-h` or `--help`** → writes usage to **`req.Stdout`** and returns `(ExitOK, false)`.
- **Invalid flags** → writes the error and usage to **`req.Stderr`** and returns `(ExitUsage, false)`.

## Returning Errors with `HandleErr`

Wrap an `ErrorHandler` (`func(context.Context, gim.Request) error`) with `gim.HandleErr` to use normal Go `return err` flow:

```go
gim.Command{
	Name:    "deploy",
	Summary: "Deploy a service",
	Run:     gim.HandleErr(handleDeploy),
}
```

How `HandleErr` maps errors to exit codes:
- `nil` → returns `ExitOK` (`0`).
- `gim.Exit(code)` → returns `code` silently without printing to `req.Stderr`.
- `gim.Errorf(code, ...)` → prints the message to `req.Stderr` and returns `code` (supports `%w`).
- Any other `error` → prints the message to `req.Stderr` and returns `ExitError` (`1`).

## Using `spf13/pflag` Instead

If you need POSIX short/long flags (`-f` / `--force`) or flags after positional arguments, use `pflag` directly inside your handler—no changes to `gim` are needed:

```go
pfs := pflag.NewFlagSet("deploy", pflag.ContinueOnError)
pfs.SetOutput(req.Stderr)
force := pfs.BoolP("force", "f", false, "force deploy")
if err := pfs.Parse(req.Args); err != nil {
	if errors.Is(err, pflag.ErrHelp) {
		return gim.ExitOK
	}
	return gim.ExitUsage
}
```
