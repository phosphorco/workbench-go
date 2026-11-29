package setup

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/phosphorco/workbench-go/internal/contract"
)

const derivedSubject = "amends \"workbench-contract:/0.15.0/InPlaceSubject.pkl\"\n\nentrypoint = \"https://github.com/phosphorco/mono\"\n"

const derivedDeclaration = `amends "workbench-contract:/0.15.0/Repository.pkl"

root = new RootManifest {
  packageJson {
    fields {
      ["name"] = "mono"
      ["private"] = true
      ["workspaces"] = new Listing { "pkg/@a/*" }
      ["devDependencies"] = new Mapping { ["typescript"] = "5.9.3" }
    }
  }
}
packages {
  ["@a/core"] {
    directory = "pkg/@a/core"
    exports = new DerivedExports {}
    roles {
      ["sources"] { include = new Listing { "./src"; "./testing/src" } }
    }
  }
  ["@a/app"] {
    directory = "pkg/@a/app"
  }
}
`

// derivedRepository creates a committed 0.15 in-place checkout whose @a/core
// derives its exports; files adds or overrides source files.
func derivedRepository(t *testing.T, declaration string, files map[string]string) string {
	t.Helper()
	tree := map[string]string{
		"workbench-subject.pkl":                  derivedSubject,
		"workbench.pkl":                          declaration,
		"pkg/@a/core/src/Core.ts":                "export const core = 1\n",
		"pkg/@a/core/src/a/Nested.ts":            "export const nested = 1\n",
		"pkg/@a/core/src/View.tsx":               "export const View = 1\n",
		"pkg/@a/core/src/internal/Hidden.ts":     "export const hidden = 1\n",
		"pkg/@a/core/src/main.ts":                "export const main = 1\n",
		"pkg/@a/core/testing/src/CoreFixture.ts": "export const fixture = 1\n",
		"pkg/@a/app/src/main.ts":                 "import { core } from \"@a/core/Core\"\nimport { nested } from \"@a/core/a/Nested\"\nexport const app = core + nested\n",
	}
	for name, contents := range files {
		if contents == "" {
			delete(tree, name) // an empty override removes the file
			continue
		}
		tree[name] = contents
	}
	return golden0140Checkout(t, tree)
}

func TestInPlaceDerivedExportsRenderAndCheck(t *testing.T) {
	toolchain := inPlaceToolchain(t)
	ctx := context.Background()
	root := derivedRepository(t, derivedDeclaration, nil)
	if _, err := runInPlace(ctx, root, toolchain); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "pkg/@a/core/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := `  "exports": {
    "./Core": "./src/Core.ts",
    "./View": "./src/View.tsx",
    "./a/Nested": "./src/a/Nested.ts",
    "./testing/CoreFixture": "./testing/src/CoreFixture.ts"
  }
`
	if !strings.Contains(string(manifest), want) {
		t.Fatalf("derived exports not rendered sorted:\n%s", manifest)
	}
	inPlaceGit(t, root, "add", "-A")
	inPlaceGit(t, root, "commit", "-q", "-m", "owned files")
	if report, err := CheckInPlace(ctx, root, toolchain); err != nil || !report.Equal() {
		t.Fatalf("--check after setup = %#v, %v", report, err)
	}
	// A new, untracked module changes the derived exports, and --check reports
	// the owned package.json like any other owned field.
	write(t, filepath.Join(root, "pkg/@a/core/src/Added.ts"), "export const added = 1\n")
	report, err := CheckInPlace(ctx, root, toolchain)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Differing) != 1 || report.Differing[0].Path != "pkg/@a/core/package.json" || !strings.Contains(report.Differing[0].Diff, `+    "./Added": "./src/Added.ts",`) {
		t.Fatalf("--check did not report the new derived export: %#v", report)
	}
	// An ignored module is never an input.
	if err := os.Remove(filepath.Join(root, "pkg/@a/core/src/Added.ts")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".gitignore"), "Ignored.ts\n")
	write(t, filepath.Join(root, "pkg/@a/core/src/Ignored.ts"), "export const ignored = 1\n")
	inPlaceGit(t, root, "add", ".gitignore")
	inPlaceGit(t, root, "commit", "-q", "-m", "ignore")
	if report, err := CheckInPlace(ctx, root, toolchain); err != nil || !report.Equal() {
		t.Fatalf("an ignored module changed the derived exports: %#v, %v", report, err)
	}
}

// Importing a subpath the rule does not produce is MissingExport, as for an
// explicit mapping: internal modules, lowercase stems and retired paths.
func TestInPlaceDerivedExportsRefuseUnproducedSubpaths(t *testing.T) {
	toolchain := inPlaceToolchain(t)
	for specifier, want := range map[string]string{
		"@a/core/internal/Hidden": "remedy: src/internal/Hidden.ts is not public",
		"@a/core/main":            `remedy: src/main.ts has the non-conforming stem "main"; to make it public, rename the file to Name.ts, Name.viewmodels.ts or Name-x.ts`,
		"@a/core/Retired":         `remedy: no module of @a/core produces "./Retired"`,
	} {
		t.Run(specifier, func(t *testing.T) {
			root := derivedRepository(t, derivedDeclaration, map[string]string{
				"pkg/@a/app/src/main.ts": "import { x } from \"" + specifier + "\"\nexport const app = x\n",
			})
			_, err := CheckInPlace(context.Background(), root, toolchain)
			if err == nil || !strings.Contains(err.Error(), `participating package "@a/core" has no matching exports declaration`) ||
				!strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) || !strings.Contains(err.Error(), "Derived exports rule:") {
				t.Fatalf("import of %s = %v, want %q", specifier, err, want)
			}
		})
	}
}

func TestInPlaceDerivedExportsRefusals(t *testing.T) {
	toolchain := inPlaceToolchain(t)
	ctx := context.Background()
	for name, test := range map[string]struct {
		declaration string
		files       map[string]string
		want        string
	}{
		"a directory segment neither kebab nor Pascal": {derivedDeclaration, map[string]string{"pkg/@a/core/src/my_dir/Name.ts": "export const n = 1\n"},
			`package "@a/core": src/my_dir/Name.ts lies in directory segment "my_dir", which is neither lowercase-kebab nor PascalCase`},
		"an index module": {derivedDeclaration, map[string]string{"pkg/@a/core/src/index.ts": "export {}\n"},
			"src/index.ts is a barrel, which the derived exports rule refuses (no-public-barrels ADR); remedy: delete index.* and import the modules directly. Derived exports rule:"},
		"a key collision": {derivedDeclaration, map[string]string{"pkg/@a/core/src/Core.tsx": "export const c = 1\n"},
			`derived export "./Core" is produced by both "./src/Core.ts" and "./src/Core.tsx"`},
		"extraExports without a reason": {strings.Replace(derivedDeclaration, "exports = new DerivedExports {}", `exports = new DerivedExports { extraExports { ["./jsx-runtime"] = "./src/Core.ts" } }`, 1), nil,
			"admitted only for an explicitly declared exception, such as the @phosphor/mvvm JSX runtime"},
		"an extra target that names no file": {strings.Replace(derivedDeclaration, "exports = new DerivedExports {}", `exports = new DerivedExports { extraExports { ["./jsx-runtime"] = "./src/Missing.ts" }; exportExceptionReason = "JSX runtime" }`, 1), nil,
			`extraExports["./jsx-runtime"] (declared exception: JSX runtime) targets "./src/Missing.ts", which names no observed file`},
		"a 0.14 subject with a 0.15 declaration": {derivedDeclaration, map[string]string{"workbench-subject.pkl": strings.Replace(derivedSubject, "/0.15.0/", "/0.14.0/", 1)},
			"workbench.pkl is a 0.15.0 Repository declaration but the InPlaceSubject is 0.14.0"},
		"a 0.15 subject with a 0.14 declaration": {strings.Replace(strings.Replace(derivedDeclaration, "/0.15.0/", "/0.14.0/", 1), "exports = new DerivedExports {}", `exports { ["./Core"] = "./src/Core.ts" }`, 1), nil,
			"workbench.pkl is a 0.14.0 Repository declaration but the InPlaceSubject is 0.15.0"},
		"a 0.15 Repository with a 0.14 scope": {strings.Replace(derivedDeclaration, "packages {\n", "scopes { \"@b\" }\npackages {\n", 1), map[string]string{
			"pkg/@b/workbench.pkl": "amends \"workbench-contract:/0.14.0/PackageScopeRepository.pkl\"\n\nscope = \"@b\"\n",
		}, "declaration is 0.14.0, want exact 0.15.0"},
		"no derived module": {derivedDeclaration, map[string]string{"pkg/@a/core/src/Core.ts": "", "pkg/@a/core/src/a/Nested.ts": "", "pkg/@a/core/src/View.tsx": "", "pkg/@a/core/testing/src/CoreFixture.ts": "", "pkg/@a/app/src/main.ts": "export const app = 1\n"},
			"DerivedExports finds no module to export"},
	} {
		t.Run(name, func(t *testing.T) {
			root := derivedRepository(t, test.declaration, test.files)
			if _, err := CheckInPlace(ctx, root, toolchain); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestInPlaceContractVersionNamesTheSubject(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct{ source, want, err string }{
		{derivedSubject, "0.15.0", ""},
		{strings.Replace(derivedSubject, "/0.15.0/", "/0.14.0/", 1), "0.14.0", ""},
		{"amends \"package://github.com/phosphorco/workbench-go/releases/download/0.15.0/workbench@0.15.0#/InPlaceSubject.pkl\"\n", "0.15.0", ""},
		{"amends \"package://github.com/phosphorco/workbench-go/releases/download/0.14.0/workbench@0.14.0#/InPlaceSubject.pkl\"\n", "0.14.0", ""},
		{"amends \"workbench-contract:/0.13.0/InPlaceSubject.pkl\"\n", "", "is not a 0.14.0 or 0.15.0 contract"},
	} {
		write(t, filepath.Join(root, "workbench-subject.pkl"), test.source)
		version, err := InPlaceContractVersion(root)
		if test.err != "" {
			if err == nil || !strings.Contains(err.Error(), test.err) {
				t.Fatalf("%q: error = %v", test.source, err)
			}
			continue
		}
		if err != nil || version != test.want {
			t.Fatalf("%q = %s, %v", test.source, version, err)
		}
	}
}

func TestContextWorkbenchRefusesDerivedExports(t *testing.T) {
	yes := true
	declaration := contract.Declaration{Packages: map[string]contract.PackagePolicy{"@a/b": {Private: &yes, DerivedExports: &contract.DerivedExports{Roots: map[string]string{"src": ""}}}}}
	if err := refuseInPlaceLayout("phosphorco/mono", "0.15.0", declaration); err == nil || !strings.Contains(err.Error(), "packages[@a/b].exports (DerivedExports)") {
		t.Fatalf("DerivedExports in a context Workbench = %v", err)
	}
}

// The Pkl default roots are the ones the gate's dump and the docs name.
func TestDerivedExportsPklDefaultRoots(t *testing.T) {
	evaluator := requireEvaluator(t)
	for _, uri := range []string{localV0150RepositoryURI, localV0150PackageScopeURI} {
		body := `packages { ["cli"] { exports = new DerivedExports {} } }`
		name := "cli"
		if uri == localV0150PackageScopeURI {
			body = "scope = \"@a\"\n" + `packages { ["@a/cli"] { exports = new DerivedExports {} } }`
			name = "@a/cli"
		}
		declaration, err := EvaluateCurrentDeclaration(context.Background(), evaluator, []byte("amends \""+uri+"\"\n"+body+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		derived := declaration.Packages[name].DerivedExports
		if derived == nil || !reflect.DeepEqual(derived.Roots, contract.DefaultDerivedExportRoots()) || len(derived.ExtraExports) != 0 || derived.ExportExceptionReason != nil {
			t.Fatalf("%s default DerivedExports = %#v", uri, derived)
		}
	}
}

// An empty roots mapping is refused by the schema itself.
func TestDerivedExportsPklRefusesEmptyRoots(t *testing.T) {
	evaluator := requireEvaluator(t)
	source := []byte("amends \"" + localV0150RepositoryURI + "\"\n" + `packages { ["cli"] { exports = new DerivedExports { roots = new Mapping {} } } }` + "\n")
	if _, err := EvaluateCurrentDeclaration(context.Background(), evaluator, source); err == nil || !strings.Contains(err.Error(), "isEmpty") {
		t.Fatalf("empty roots = %v", err)
	}
}
