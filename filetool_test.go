package filetool

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadRange(t *testing.T) {
	path := tempFile(t, "abcdef")
	got, err := ReadRange(path, 2, 3)
	if err != nil || string(got) != "cde" {
		t.Fatalf("ReadRange = %q, %v", got, err)
	}
	got, err = ReadRange(path, 4, -1)
	if err != nil || string(got) != "ef" {
		t.Fatalf("ReadRange to EOF = %q, %v", got, err)
	}
	assertCode(t, readRangeError(path, -1, 1), "invalid_range")
	assertCode(t, readRangeError(filepath.Join(t.TempDir(), "missing"), 0, -1), "read_failed")
}

func TestReadLines(t *testing.T) {
	path := tempFile(t, "one\ntwo\nthree")
	got, err := ReadLines(path, 2, 2)
	if err != nil || string(got) != "two\n" {
		t.Fatalf("ReadLines = %q, %v", got, err)
	}
	got, err = ReadLines(path, 2, 0)
	if err != nil || string(got) != "two\nthree" {
		t.Fatalf("ReadLines to EOF = %q, %v", got, err)
	}
	got, err = ReadLines(path, 9, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("ReadLines past EOF = %q, %v", got, err)
	}
	_, err = ReadLines(path, 0, 0)
	assertCode(t, err, "invalid_range")
	_, err = ReadLines(filepath.Join(t.TempDir(), "missing"), 1, 0)
	assertCode(t, err, "read_failed")
}

func TestWriteAndInsert(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := Write(path, []byte("ac")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("ac")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, %v", info.Mode().Perm(), err)
	}
	if err := Insert(path, 1, []byte("b")); err != nil {
		t.Fatal(err)
	}
	if err := Insert(path, -1, []byte("d")); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "abcd")
	assertCode(t, Insert(path, 99, nil), "invalid_range")
	assertCode(t, Insert(filepath.Join(t.TempDir(), "missing"), 0, nil), "read_failed")
	assertCode(t, Write(t.TempDir(), []byte("x")), "write_failed")
}

func TestInsertLine(t *testing.T) {
	path := tempFile(t, "one\nthree")
	if err := InsertLine(path, 2, []byte("two\n")); err != nil {
		t.Fatal(err)
	}
	if err := InsertLine(path, 4, []byte("\nfour")); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "one\ntwo\nthree\nfour")
	assertCode(t, InsertLine(path, 9, nil), "invalid_range")
}

func TestEditUniqueAndRange(t *testing.T) {
	path := tempFile(t, "before old after old")
	matches, err := Edit(path, []byte("old"), []byte("new"), EditOptions{Start: 7, End: 10})
	if err != nil || matches != 1 {
		t.Fatalf("Edit = %d, %v", matches, err)
	}
	assertFile(t, path, "before new after old")
}

func TestEditRejectsMissingAmbiguousAndInvalid(t *testing.T) {
	path := tempFile(t, "old old")
	_, err := Edit(path, []byte("missing"), nil, EditOptions{End: -1})
	assertCode(t, err, "match_not_found")
	_, err = Edit(path, []byte("old"), nil, EditOptions{End: -1})
	assertCode(t, err, "ambiguous_match")
	assertFile(t, path, "old old")
	_, err = Edit(path, nil, nil, EditOptions{End: -1})
	assertCode(t, err, "invalid_match")
	_, err = Edit(path, []byte("old"), nil, EditOptions{Start: 9, End: -1})
	assertCode(t, err, "invalid_range")
	_, err = Edit(filepath.Join(t.TempDir(), "missing"), []byte("x"), nil, EditOptions{End: -1})
	assertCode(t, err, "read_failed")
}

func TestEditAll(t *testing.T) {
	path := tempFile(t, "old old old")
	matches, err := Edit(path, []byte("old"), []byte("new"), EditOptions{End: -1, ReplaceAll: true})
	if err != nil || matches != 3 {
		t.Fatalf("Edit all = %d, %v", matches, err)
	}
	assertFile(t, path, "new new new")
}

func readRangeError(path string, offset, length int64) error {
	_, err := ReadRange(path, offset, length)
	return err
}

func tempFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("file = %q, %v; want %q", got, err, want)
	}
}

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != want {
		t.Fatalf("error = %#v; want code %q", err, want)
	}
}
