# Streaming

`gim` injects `Stdin` (`io.Reader`) and `Stdout`/`Stderr` (`io.Writer`) directly on `Request` with no internal buffering—ideal for Unix filters, live logs, and large NDJSON pipelines.

## Safe Defaults (`Request.Normalize`)

`Router`, `Chain`, `HandleErr`, and `Exec` automatically normalize incoming requests:
- `nil` `Stdin` becomes an empty reader (`io.EOF`).
- `nil` `Stdout` and `Stderr` become `io.Discard`.

Your handlers can read and write streams safely without `nil` checks, and tests only need to provide the streams they assert on.

## Streaming NDJSON Filter

`gim.DecodeJSON` and `gim.WriteJSON` work directly on `io.Reader` and `io.Writer`. Each `WriteJSON` call emits one newline-delimited JSON object:

```go
type logEntry struct {
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

func handleFilter(_ context.Context, req gim.Request) error {
	scanner := bufio.NewScanner(req.Stdin)
	for scanner.Scan() {
		var entry logEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return fmt.Errorf("invalid json: %w", err)
		}
		if entry.Level == "error" {
			if err := gim.WriteJSON(req.Stdout, entry); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
```

Each matching line is written immediately before `Stdin` closes, so large streams never accumulate in memory.
