package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestWriteGolden0140 produced testdata/golden-0.14.0. It was run once in a
// worktree at tag 0.14.0 (with the golden0140 fixture and writer copied there):
//
//	git worktree add /tmp/wb-0.14.0 0.14.0
//	cp internal/setup/golden0140_*_test.go /tmp/wb-0.14.0/internal/setup/
//	(cd /tmp/wb-0.14.0 && WORKBENCH_GOLDEN_OUTPUT=<dir> go test ./internal/setup -run TestWriteGolden0140)
//
// Running it on later code would regenerate from that code, so it is only a
// record of the procedure; the comparison is TestGolden0140ProjectionIsByteIdentical.
func TestWriteGolden0140(t *testing.T) {
	output := os.Getenv("WORKBENCH_GOLDEN_OUTPUT")
	if output == "" {
		t.Skip("WORKBENCH_GOLDEN_OUTPUT unset")
	}
	toolchain := NewToolchain(requireEvaluator(t), requireBun(t))
	for _, fixture := range golden0140Fixtures() {
		root := golden0140Checkout(t, fixture.files)
		admission, err := InPlaceAdmission(context.Background(), root, toolchain)
		if err != nil {
			t.Fatalf("%s: %v", fixture.name, err)
		}
		for name, contents := range admission.Contents {
			target := filepath.Join(output, fixture.name, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, contents, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// golden0140Checkout writes files into a committed checkout whose origin names
// phosphorco/mono.
func golden0140Checkout(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, contents := range files {
		write(t, filepath.Join(root, filepath.FromSlash(name)), contents)
	}
	inPlaceGit(t, root, "init", "-q", "-b", "main")
	inPlaceGit(t, root, "remote", "add", "origin", "git@github.com:phosphorco/mono.git")
	inPlaceGit(t, root, "add", "-A")
	inPlaceGit(t, root, "commit", "-q", "-m", "init")
	return root
}
