package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readPayload(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(data)
}

func runRead(args []string, stdin, cwd string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr, cwd, "")
	return code, stdout.String(), stderr.String()
}

func seedReadFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("seed %s: %v", path, err)
	}
}

func TestReadPrintsPagedContents(t *testing.T) {
	cwd := t.TempDir()
	seedReadFile(t, filepath.Join(cwd, "ex", "lines.txt"), "one\ntwo\nthree\nfour\n")
	seedReadFile(t, filepath.Join(cwd, "ex", "nonl.txt"), "one\ntwo")
	seedReadFile(t, filepath.Join(cwd, "ex", "crlf.txt"), "one\r\ntwo\r\n")
	seedReadFile(t, filepath.Join(cwd, "ex", "empty.txt"), "")

	cases := []struct {
		name   string
		fields map[string]any
		want   string
	}{
		{"full", map[string]any{"file": "ex/lines.txt"}, "one\ntwo\nthree\nfour\n"},
		{"offset", map[string]any{"file": "ex/lines.txt", "offset": 2}, "two\nthree\nfour\n"},
		{"max_lines", map[string]any{"file": "ex/lines.txt", "max_lines": 2}, "one\ntwo\n"},
		{"offset_and_max_lines", map[string]any{"file": "ex/lines.txt", "offset": 2, "max_lines": 2}, "two\nthree\n"},
		{"offset_past_eof", map[string]any{"file": "ex/lines.txt", "offset": 5}, ""},
		{"max_bytes", map[string]any{"file": "ex/lines.txt", "max_bytes": 4}, "one\n"},
		{"max_bytes_truncates_line", map[string]any{"file": "ex/lines.txt", "max_bytes": 5}, "one\nt"},
		{"combined_limits", map[string]any{"file": "ex/lines.txt", "offset": 2, "max_lines": 2, "max_bytes": 5}, "two\nt"},
		{"no_trailing_newline", map[string]any{"file": "ex/nonl.txt"}, "one\ntwo"},
		{"offset_no_trailing_newline", map[string]any{"file": "ex/nonl.txt", "offset": 2}, "two"},
		{"crlf_preserved", map[string]any{"file": "ex/crlf.txt", "offset": 2}, "two\r\n"},
		{"empty_file", map[string]any{"file": "ex/empty.txt"}, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRead([]string{readPayload(t, tc.fields)}, "", cwd)
			if code != 0 {
				t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestReadRejectsInvalidArguments(t *testing.T) {
	cwd := t.TempDir()
	seedReadFile(t, filepath.Join(cwd, "ex", "file.txt"), "body\n")

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", nil},
		{"malformed_json", []string{"not json"}},
		{"non_object", []string{"[]"}},
		{"missing_file", []string{"{}"}},
		{"empty_file", []string{`{"file":""}`}},
		{"unknown_field", []string{`{"file":"ex/file.txt","bogus":1}`}},
		{"offset_zero", []string{`{"file":"ex/file.txt","offset":0}`}},
		{"offset_negative", []string{`{"file":"ex/file.txt","offset":-1}`}},
		{"max_lines_zero", []string{`{"file":"ex/file.txt","max_lines":0}`}},
		{"max_bytes_zero", []string{`{"file":"ex/file.txt","max_bytes":0}`}},
		{"offset_non_integer", []string{`{"file":"ex/file.txt","offset":1.5}`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRead(tc.args, "", cwd)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "read: ") {
				t.Errorf("stderr = %q, want prefix %q", stderr, "read: ")
			}
		})
	}
}

func TestReadRuntimeErrorsAndPathResolution(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	seedReadFile(t, filepath.Join(project, "ex", "file.txt"), "inside\n")
	seedReadFile(t, filepath.Join(root, "outside.txt"), "outside\n")

	cases := []struct {
		name string
		file string
		want string
	}{
		{"relative_to_cwd", "ex/file.txt", "inside\n"},
		{"parent_relative", "../outside.txt", "outside\n"},
		{"absolute", filepath.Join(root, "outside.txt"), "outside\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRead([]string{readPayload(t, map[string]any{"file": tc.file})}, "", project)
			if code != 0 {
				t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}

	t.Run("stdin_json", func(t *testing.T) {
		code, stdout, stderr := runRead([]string{"--json"}, `{"file":"ex/file.txt"}`, project)
		if code != 0 {
			t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
		}
		if stdout != "inside\n" {
			t.Errorf("stdout = %q, want %q", stdout, "inside\n")
		}
	})

	for _, tc := range []struct {
		name string
		file string
	}{
		{"missing_file", "ex/missing.txt"},
		{"directory", "ex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runRead([]string{readPayload(t, map[string]any{"file": tc.file})}, "", project)
			if code != 1 {
				t.Fatalf("exit = %d, want 1 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "read: ") {
				t.Errorf("stderr = %q, want prefix %q", stderr, "read: ")
			}
		})
	}
}
