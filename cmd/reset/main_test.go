package main

import (
	"os"
	"strings"
	"testing"
)

func TestGenerateWithStaleResetAndSourceError(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module example.com/resetfixture\n\ngo 1.26.2\n")
	write("model.go", "package model\n\n// generate:reset\ntype Model struct { Old int }\n")
	if err := generate(); err != nil {
		t.Fatalf("initial generation: %v", err)
	}
	before, err := os.ReadFile(outputName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("consumer", 0o755); err != nil {
		t.Fatal(err)
	}
	write("consumer/use.go", "package consumer\n\nimport \"example.com/resetfixture\"\n\nfunc use(m *model.Model) { m.Reset() }\n")

	write("model.go", "package model\n\n// generate:reset\ntype Model struct { Current int }\n")
	write("broken.go", "package model\n\nvar count int = true\n")
	if err := generate(); err == nil || !strings.Contains(err.Error(), "broken.go") {
		t.Fatalf("generation error = %v, want an error in broken.go", err)
	}
	after, err := os.ReadFile(outputName)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("generation rewrote output despite an error in source code")
	}

	if err := os.Remove("broken.go"); err != nil {
		t.Fatal(err)
	}
	if err := generate(); err != nil {
		t.Fatalf("regeneration with only stale generated code: %v", err)
	}
	updated, err := os.ReadFile(outputName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "r.Current = 0") || strings.Contains(string(updated), "r.Old") {
		t.Fatalf("regeneration did not replace the old field:\n%s", updated)
	}
	if err := generate(); err != nil {
		t.Fatalf("repeated generation: %v", err)
	}
}
