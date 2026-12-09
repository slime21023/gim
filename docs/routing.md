# Routing

`gim.Router` matches the first argument in `req.Args` to a `Command` and automatically renders aligned help output.

## Single-Level Router

Define each command as a flat function and register them in `gim.Router`:

```go
router := gim.Router(
	gim.Command{Name: "create", Summary: "Create a user", Run: handleCreate},
	gim.Command{Name: "delete", Summary: "Delete a user", Run: handleDelete},
)
```

## Subcommands

Because `gim.Router` returns a `gim.Handler`, you can attach one router as a subcommand of another without deep inline nesting:

```go
userCmd := gim.Router(
	gim.Command{Name: "create", Summary: "Create a user", Run: handleCreate},
	gim.Command{Name: "delete", Summary: "Delete a user", Run: handleDelete},
)

root := gim.Router(
	gim.Command{Name: "ping", Summary: "Health check", Run: handlePing},
	gim.Command{Name: "user", Summary: "Manage users", Run: userCmd},
)
```

Running `app user create alice`:
1. `root` matches `"user"` and forwards `["create", "alice"]` to `userCmd`.
2. `userCmd` matches `"create"` and forwards `["alice"]` to `handleCreate`.
3. `gim.CommandPath(ctx)` inside `handleCreate` returns `[]string{"user", "create"}`.

## Reading the Matched Command Path

Use `gim.CommandPath(ctx)` to build accurate flag usage headers:

```go
func handleCreate(ctx context.Context, req gim.Request) error {
	cmdName := strings.Join(gim.CommandPath(ctx), " ") // "user create"
	fs := gim.NewFlagSet(cmdName, req)
	if code, ok := gim.ParseFlags(fs, req); !ok {
		return gim.Exit(code)
	}
	// ...
	return nil
}
```

## Built-in Help & Exit Codes

| Input | Stream | Exit Code | Output |
| :--- | :--- | :---: | :--- |
| No args, `-h`, `--help`, `help` | `Stdout` | `0` | Aligned command list (`Usage: <path> <command>` when nested) |
| `help <subcmd>` | Target | `0` | Forwards `--help` to the target subcommand |
| Unknown command | `Stderr` | `2` | `unknown command: <name>` plus command list |
