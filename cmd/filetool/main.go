package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	filetool "github.com/jherman4/agent-filetool"
)

type result struct {
	OK      bool       `json:"ok"`
	Command string     `json:"command,omitempty"`
	Path    string     `json:"path,omitempty"`
	Bytes   int        `json:"bytes,omitempty"`
	Matches int        `json:"matches,omitempty"`
	Error   *errorJSON `json:"error,omitempty"`
}

type errorJSON struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
	Matches int    `json:"matches,omitempty"`
}

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return fail(stderr, "usage", "expected command: read, write, insert, or edit", nil)
	}
	var err error
	switch args[0] {
	case "read":
		err = runRead(args[1:], stdout)
	case "write":
		err = runWrite(args[1:], stdin, stdout)
	case "insert":
		err = runInsert(args[1:], stdin, stdout)
	case "edit":
		err = runEdit(args[1:], stdout)
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, "usage: filetool <read|write|insert|edit> [options] PATH")
		return 0
	default:
		err = cliError("usage", "unknown command: "+args[0])
	}
	if err != nil {
		return fail(stderr, "operation_failed", err.Error(), err)
	}
	return 0
}

func runRead(args []string, stdout io.Writer) error {
	fs := newFlagSet("read")
	offset := fs.Int64("offset", 0, "starting byte offset")
	length := fs.Int64("length", -1, "byte count; -1 means EOF")
	lines := fs.String("lines", "", "one-based inclusive START[:END]")
	path, err := parsePath(fs, args)
	if err != nil {
		return err
	}
	var data []byte
	if *lines != "" {
		if flagWasSet(fs, "offset") || flagWasSet(fs, "length") {
			return cliError("usage", "--lines cannot be combined with --offset or --length")
		}
		start, end, err := parseLines(*lines)
		if err != nil {
			return err
		}
		data, err = filetool.ReadLines(path, start, end)
	} else {
		data, err = filetool.ReadRange(path, *offset, *length)
	}
	if err != nil {
		return err
	}
	_, err = stdout.Write(data)
	return err
}

func runWrite(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := newFlagSet("write")
	data := fs.String("data", "", "literal content")
	input := fs.String("input", "", "content file, or - for stdin")
	path, err := parsePath(fs, args)
	if err != nil {
		return err
	}
	content, err := contentFrom(fs, *data, *input, stdin)
	if err != nil {
		return err
	}
	if err := filetool.Write(path, content); err != nil {
		return err
	}
	return emit(stdout, result{OK: true, Command: "write", Path: path, Bytes: len(content)})
}

func runInsert(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := newFlagSet("insert")
	offset := fs.Int64("offset", 0, "byte offset; -1 means EOF")
	line := fs.Int("line", 0, "insert before one-based line")
	data := fs.String("data", "", "literal content")
	input := fs.String("input", "", "content file, or - for stdin")
	path, err := parsePath(fs, args)
	if err != nil {
		return err
	}
	hasOffset, hasLine := flagWasSet(fs, "offset"), flagWasSet(fs, "line")
	if hasOffset == hasLine {
		return cliError("usage", "exactly one of --offset or --line is required")
	}
	content, err := contentFrom(fs, *data, *input, stdin)
	if err != nil {
		return err
	}
	if hasLine {
		err = filetool.InsertLine(path, *line, content)
	} else {
		err = filetool.Insert(path, *offset, content)
	}
	if err != nil {
		return err
	}
	return emit(stdout, result{OK: true, Command: "insert", Path: path, Bytes: len(content)})
}

func runEdit(args []string, stdout io.Writer) error {
	fs := newFlagSet("edit")
	old := fs.String("old", "", "exact content to replace")
	newValue := fs.String("new", "", "replacement content")
	all := fs.Bool("all", false, "replace all matches")
	start := fs.Int64("start", 0, "range start byte")
	end := fs.Int64("end", -1, "range end byte; -1 means EOF")
	path, err := parsePath(fs, args)
	if err != nil {
		return err
	}
	if !flagWasSet(fs, "old") {
		return cliError("usage", "--old is required")
	}
	matches, err := filetool.Edit(path, []byte(*old), []byte(*newValue), filetool.EditOptions{Start: *start, End: *end, ReplaceAll: *all})
	if err != nil {
		return err
	}
	return emit(stdout, result{OK: true, Command: "edit", Path: path, Matches: matches})
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parsePath(fs *flag.FlagSet, args []string) (string, error) {
	if err := fs.Parse(args); err != nil {
		return "", cliError("usage", err.Error())
	}
	if fs.NArg() != 1 {
		return "", cliError("usage", "exactly one path is required")
	}
	return fs.Arg(0), nil
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func contentFrom(fs *flag.FlagSet, data, input string, stdin io.Reader) ([]byte, error) {
	hasData, hasInput := flagWasSet(fs, "data"), flagWasSet(fs, "input")
	if hasData && hasInput {
		return nil, cliError("usage", "--data and --input are mutually exclusive")
	}
	if hasData {
		return []byte(data), nil
	}
	if !hasInput || input == "-" {
		content, err := io.ReadAll(stdin)
		if err != nil {
			return nil, cliError("input_failed", err.Error())
		}
		return content, nil
	}
	content, err := os.ReadFile(input)
	if err != nil {
		return nil, &filetool.Error{Code: "input_failed", Path: input, Message: err.Error(), Err: err}
	}
	return content, nil
}

func parseLines(value string) (int, int, error) {
	parts := strings.Split(value, ":")
	if len(parts) > 2 || parts[0] == "" {
		return 0, 0, cliError("usage", "--lines must be START or START:END")
	}
	start, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, cliError("usage", "invalid line start")
	}
	end := start
	if len(parts) == 2 {
		end = 0
		if parts[1] != "" {
			end, err = strconv.Atoi(parts[1])
			if err != nil {
				return 0, 0, cliError("usage", "invalid line end")
			}
		}
	}
	return start, end, nil
}

func cliError(code, message string) error {
	return &filetool.Error{Code: code, Message: message}
}

func fail(stderr io.Writer, fallbackCode, fallbackMessage string, err error) int {
	e := &errorJSON{Code: fallbackCode, Message: fallbackMessage}
	var typed *filetool.Error
	if errors.As(err, &typed) {
		e.Code, e.Message, e.Path, e.Matches = typed.Code, typed.Message, typed.Path, typed.Matches
	}
	_ = json.NewEncoder(stderr).Encode(result{OK: false, Error: e})
	return 1
}

func emit(w io.Writer, value result) error { return json.NewEncoder(w).Encode(value) }
