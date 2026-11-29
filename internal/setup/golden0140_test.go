package setup

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGolden0140ProjectionIsByteIdentical projects every in-place 0.14 fixture
// with the current code and requires the exact owned files the released
// 0.14.0 code produced (testdata/golden-0.14.0, written at tag 0.14.0 by
// TestWriteGolden0140). The 0.15.0 twin amends the 0.15.0 contracts with the
// same explicit exports; the derived twin replaces every explicit mapping with
// DerivedExports, which here produces the same exports. Both must produce the
// same bytes.
func TestGolden0140ProjectionIsByteIdentical(t *testing.T) {
	toolchain := NewToolchain(requireEvaluator(t), requireBunUnlessCI(t))
	for _, variant := range []struct {
		name    string
		rewrite func(string, string) string
	}{
		{"0.14.0", func(_, contents string) string { return contents }},
		{"0.15.0", func(name, contents string) string { return golden0150Twin(name, contents) }},
		{"0.15.0-derived", func(name, contents string) string { return golden0150DerivedTwin(name, golden0150Twin(name, contents)) }},
	} {
		for _, fixture := range golden0140Fixtures() {
			t.Run(variant.name+"/"+fixture.name, func(t *testing.T) {
				files := map[string]string{}
				for name, contents := range fixture.files {
					files[name] = variant.rewrite(name, contents)
				}
				if derived := strings.Count(files["workbench.pkl"]+files["pkg/@b/workbench.pkl"], "new DerivedExports"); strings.HasSuffix(variant.name, "-derived") && derived != 3 {
					t.Fatalf("the derived twin replaced %d of 3 explicit exports", derived)
				}
				root := golden0140Checkout(t, files)
				admission, err := InPlaceAdmission(context.Background(), root, toolchain)
				if err != nil {
					t.Fatal(err)
				}
				want := readGoldenTree(t, filepath.Join("testdata", "golden-0.14.0", fixture.name))
				if len(admission.Contents) != len(want) {
					t.Fatalf("projected %d files, golden has %d", len(admission.Contents), len(want))
				}
				names := make([]string, 0, len(want))
				for name := range want {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					if got, exists := admission.Contents[name]; !exists || !bytes.Equal(got, want[name]) {
						t.Errorf("%s differs from the 0.14.0 projection:\n%s\nwant:\n%s", name, got, want[name])
					}
				}
			})
		}
	}
}

// golden0150Twin amends the 0.15.0 contracts instead of the 0.14.0 ones.
func golden0150Twin(name, contents string) string {
	if !strings.HasSuffix(name, ".pkl") {
		return contents
	}
	return strings.ReplaceAll(contents, "workbench-contract:/0.14.0/", "workbench-contract:/0.15.0/")
}

// golden0150DerivedTwin replaces the fixture's explicit exports with the
// derived form that yields the same mapping.
func golden0150DerivedTwin(name, contents string) string {
	for _, replacement := range [][2]string{
		{`    exports {
      ["./Core"] = "./src/Core.ts"
      ["./View"] = "./src/View.tsx"
      ["./jsx-*"] = "./src/Core.ts"
    }
`, `    exports = new DerivedExports {
      extraExports { ["./jsx-*"] = "./src/Core.ts" }
      exportExceptionReason = "the JSX runtime pattern names the core module"
    }
`},
		{`    exports { ["./App"] = "./src/App.ts" }`, `    exports = new DerivedExports {}`},
		{`  ["@b/util"] { exports { ["./Util"] = "./src/Util.ts" } }`, `  ["@b/util"] { exports = new DerivedExports {} }`},
	} {
		contents = strings.Replace(contents, replacement[0], replacement[1], 1)
	}
	return contents
}

func readGoldenTree(t *testing.T, golden string) map[string][]byte {
	t.Helper()
	want := map[string][]byte{}
	if err := filepath.WalkDir(golden, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(golden, path)
		want[filepath.ToSlash(relative)] = contents
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return want
}
