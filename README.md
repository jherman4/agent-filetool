# agent-filetool

`agent-filetool` is a small Go library and CLI for deterministic file operations by automation and AI agents. It uses only the caller's normal filesystem permissions: it never invokes `chmod`, `chown`, `sudo`, or other permission-changing mechanisms.

## Install

```sh
go install github.com/jherman4/agent-filetool/cmd/filetool@latest
```

## CLI

```text
filetool read [--offset N] [--length N] PATH
filetool read --lines START[:END] PATH
filetool write [--data TEXT | --input FILE] PATH
filetool insert (--offset N | --line N) [--data TEXT | --input FILE] PATH
filetool edit --old TEXT [--new TEXT] [--all] [--start N] [--end N] PATH
```

Content defaults to standard input when neither `--data` nor `--input` is supplied. `--input -` explicitly selects standard input. `--offset -1` on `insert` appends. Byte ranges are zero-based and half-open; `--length -1` and edit `--end -1` mean EOF. Line ranges are one-based and inclusive, with an omitted end meaning EOF. `insert --line N` inserts before line N; one past the last line appends.

`read` writes unmodified file bytes to stdout. Successful mutations emit one compact JSON object to stdout. Errors emit one JSON object to stderr and return a nonzero status:

```json
{"ok":false,"error":{"code":"ambiguous_match","message":"old value matched 2 times","path":"notes.txt","matches":2}}
```

Exact editing requires exactly one match by default. Zero matches and ambiguous matches fail without changing the file. Use `--all` explicitly to replace every match, and `--start`/`--end` to constrain matching to a byte range.

Examples:

```sh
filetool read config.go --lines 10:25
printf '%s' 'new contents' | filetool write output.txt
filetool insert output.txt --offset -1 --data $'\ntrailer\n'
filetool edit config.go --old 'Debug: true' --new 'Debug: false'
filetool edit log.txt --old ERROR --new WARN --all --start 100 --end 500
```

## Library

The root `filetool` package exposes `ReadRange`, `ReadLines`, `Write`, `Insert`, `InsertLine`, and `Edit`. Errors are `*filetool.Error` values with stable `Code`, `Path`, and `Matches` fields.

Writes open the destination directly with ordinary Go/OS semantics. Existing file modes remain intact, newly created files use mode `0666` filtered by the process umask, and symlinks are followed normally. No permission changes are attempted.

## Development

```sh
gofmt -w .
go test ./...
go build ./...
```
