package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// TestGenerateFitReportFailurePrintsOneDocument covers go-slide-creator-va9si:
// a failing `generate --fit-report` leaves exactly one JSON document on stdout.
func TestGenerateFitReportFailurePrintsOneDocument(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "t.json")
	deck := `{"template":"midnight-blue","output_filename":"t.pptx","slides":[{"slide_type":"content","content":[
	{"placeholder_id":"title","type":"text","text_value":"Ragged rows have differing lengths"},
	{"placeholder_id":"body","type":"table","table_value":{"headers":["A","B","C"],"rows":[["1"],["1","2","3","4","5"]]}}]}]}`
	if err := os.WriteFile(in, []byte(deck), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--fit-report", ""} {
		args := []string{"json2pptx", "--json", in, "--templates-dir", "../../templates", "--output", dir}
		if flag != "" {
			args = append(args, flag)
		}
		saved, savedOut := os.Args, os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Args, os.Stdout = args, w
		runErr := runGenerate()
		os.Args, os.Stdout = saved, savedOut
		_ = w.Close()
		out, _ := io.ReadAll(r)
		if runErr == nil {
			t.Fatalf("flag %q: expected a failing generate", flag)
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		docs := 0
		for {
			var v any
			if err := dec.Decode(&v); err != nil {
				if err != io.EOF {
					t.Errorf("flag %q: stdout is not a JSON stream: %v\n%s", flag, err, out)
				}
				break
			}
			docs++
		}
		if docs != 1 {
			t.Errorf("flag %q: stdout holds %d JSON documents, want 1\n%s", flag, docs, out)
		}
	}
}
