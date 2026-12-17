// Package filetool provides predictable file reading and mutation operations.
package filetool

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// Error describes a file operation failure in a machine-readable form.
type Error struct {
	Code    string
	Path    string
	Message string
	Matches int
	Err     error
}

func (e *Error) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

func operationError(code, path string, err error) *Error {
	return &Error{Code: code, Path: path, Message: err.Error(), Err: err}
}

// ReadRange returns bytes in the half-open range [offset, offset+length).
// A length of -1 reads through the end of the file.
func ReadRange(path string, offset, length int64) ([]byte, error) {
	if offset < 0 || length < -1 {
		return nil, &Error{Code: "invalid_range", Path: path, Message: "offset must be non-negative and length must be -1 or non-negative"}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, operationError("read_failed", path, err)
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, operationError("read_failed", path, err)
	}
	if length == -1 {
		data, err := io.ReadAll(f)
		if err != nil {
			return nil, operationError("read_failed", path, err)
		}
		return data, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, length))
	if err != nil {
		return nil, operationError("read_failed", path, err)
	}
	return data, nil
}

// ReadLines returns inclusive one-based lines. An end of 0 reads through EOF.
func ReadLines(path string, start, end int) ([]byte, error) {
	if start < 1 || end < 0 || (end != 0 && end < start) {
		return nil, &Error{Code: "invalid_range", Path: path, Message: "line start must be at least 1 and end must be 0 or at least start"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, operationError("read_failed", path, err)
	}
	starts := lineStarts(data)
	if start > len(starts) {
		return []byte{}, nil
	}
	from := starts[start-1]
	to := len(data)
	if end != 0 && end < len(starts) {
		to = starts[end]
	}
	return data[from:to], nil
}

// Write replaces path's contents, or creates it using normal process permissions and umask.
func Write(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return operationError("write_failed", path, err)
	}
	if err := writeAndClose(f, data); err != nil {
		return operationError("write_failed", path, err)
	}
	return nil
}

// Insert adds data at a byte offset. Offset -1 means EOF.
func Insert(path string, offset int64, insertion []byte) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return operationError("read_failed", path, err)
	}
	if offset == -1 {
		offset = int64(len(data))
	}
	if offset < 0 || offset > int64(len(data)) {
		return &Error{Code: "invalid_range", Path: path, Message: fmt.Sprintf("offset %d is outside file size %d", offset, len(data))}
	}
	result := make([]byte, 0, len(data)+len(insertion))
	result = append(result, data[:offset]...)
	result = append(result, insertion...)
	result = append(result, data[offset:]...)
	return Write(path, result)
}

// InsertLine inserts data before a one-based line. Line count+1 means EOF.
func InsertLine(path string, line int, insertion []byte) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return operationError("read_failed", path, err)
	}
	starts := lineStarts(data)
	if line < 1 || line > len(starts)+1 {
		return &Error{Code: "invalid_range", Path: path, Message: fmt.Sprintf("line %d is outside valid range 1..%d", line, len(starts)+1)}
	}
	offset := len(data)
	if line <= len(starts) {
		offset = starts[line-1]
	}
	result := make([]byte, 0, len(data)+len(insertion))
	result = append(result, data[:offset]...)
	result = append(result, insertion...)
	result = append(result, data[offset:]...)
	return Write(path, result)
}

// EditOptions controls exact byte replacement. End -1 means EOF.
type EditOptions struct {
	Start      int64
	End        int64
	ReplaceAll bool
}

// Edit replaces exact matches in the half-open byte range [Start, End).
// By default exactly one match is required.
func Edit(path string, old, replacement []byte, options EditOptions) (int, error) {
	if len(old) == 0 {
		return 0, &Error{Code: "invalid_match", Path: path, Message: "old value must not be empty"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, operationError("read_failed", path, err)
	}
	end := options.End
	if end == -1 {
		end = int64(len(data))
	}
	if options.Start < 0 || end < options.Start || end > int64(len(data)) {
		return 0, &Error{Code: "invalid_range", Path: path, Message: fmt.Sprintf("range [%d,%d) is outside file size %d", options.Start, end, len(data))}
	}
	section := data[options.Start:end]
	count := bytes.Count(section, old)
	if count == 0 {
		return 0, &Error{Code: "match_not_found", Path: path, Message: "old value was not found", Matches: 0}
	}
	if count > 1 && !options.ReplaceAll {
		return 0, &Error{Code: "ambiguous_match", Path: path, Message: fmt.Sprintf("old value matched %d times", count), Matches: count}
	}
	limit := 1
	if options.ReplaceAll {
		limit = -1
	}
	changed := bytes.Replace(section, old, replacement, limit)
	result := make([]byte, 0, len(data)-len(section)+len(changed))
	result = append(result, data[:options.Start]...)
	result = append(result, changed...)
	result = append(result, data[end:]...)
	if err := Write(path, result); err != nil {
		return 0, err
	}
	if options.ReplaceAll {
		return count, nil
	}
	return 1, nil
}

func lineStarts(data []byte) []int {
	starts := []int{0}
	for i, b := range data {
		if b == '\n' && i+1 < len(data) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func writeAndClose(f *os.File, data []byte) error {
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	return errors.Join(writeErr, closeErr)
}
