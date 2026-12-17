package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	if code := run([]string{"write", "--data", "one\nthree", path}, strings.NewReader(""), stdout, stderr); code != 0 {
		t.Fatalf("write code=%d stderr=%s", code, stderr)
	}
	stdout.Reset()
	if code := run([]string{"insert", "--line", "2", "--data", "two\n", path}, strings.NewReader(""), stdout, stderr); code != 0 {
		t.Fatalf("insert code=%d stderr=%s", code, stderr)
	}
	stdout.Reset()
	if code := run([]string{"edit", "--old", "three", "--new", "THREE", path}, strings.NewReader(""), stdout, stderr); code != 0 {
		t.Fatalf("edit code=%d stderr=%s", code, stderr)
	}
	stdout.Reset()
	if code := run([]string{"read", "--lines", "2:", path}, strings.NewReader(""), stdout, stderr); code != 0 || stdout.String() != "two\nTHREE" {
		t.Fatalf("read code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
}

func TestRunInputFileAndStdin(t *testing.T) {
	dir := t.TempDir()
	input, path := filepath.Join(dir, "input"), filepath.Join(dir, "output")
	if err := os.WriteFile(input, []byte("from file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"write", "--input", input, path}, strings.NewReader("ignored"), &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("write input code=%d", code)
	}
	if code := run([]string{"insert", "--offset", "-1", path}, strings.NewReader(" stdin"), &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("insert stdin code=%d", code)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "from file stdin" {
		t.Fatalf("content = %q", got)
	}
}

func TestRunMachineReadableErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x x"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	code := run([]string{"edit", "--old", "x", path}, strings.NewReader(""), &bytes.Buffer{}, stderr)
	if code != 1 {
		t.Fatalf("code = %d", code)
	}
	var got result
	if err := json.Unmarshal(stderr.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || got.Error == nil || got.Error.Code != "ambiguous_match" || got.Error.Matches != 2 {
		t.Fatalf("result = %#v", got)
	}
}

func TestRunUsageErrors(t *testing.T) {
	tests := [][]string{
		nil,
		{"unknown"},
		{"write"},
		{"write", "--data", "x", "--input", "-", "file"},
		{"insert", "--data", "x", "file"},
		{"insert", "--offset", "0", "--line", "1", "file"},
		{"edit", "file"},
		{"read", "--lines", "bad", "file"},
		{"read", "--lines", "1", "--offset", "0", "file"},
	}
	for _, args := range tests {
		if code := run(args, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
			t.Errorf("run(%q) code = %d", args, code)
		}
	}
}

func TestRunHelp(t *testing.T) {
	stdout := &bytes.Buffer{}
	if code := run([]string{"help"}, strings.NewReader(""), stdout, &bytes.Buffer{}); code != 0 || !strings.Contains(stdout.String(), "usage:") {
		t.Fatalf("help code=%d output=%q", code, stdout)
	}
}
