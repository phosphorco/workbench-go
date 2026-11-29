package workspace

import (
	"reflect"
	"strings"
	"testing"

	"github.com/phosphorco/workbench-go/internal/contract"
)

func defaultDerived() contract.DerivedExports {
	return contract.DerivedExports{Roots: map[string]string{"src": "", "testing/src": "testing"}}
}

func TestDeriveExportsAppliesTheRule(t *testing.T) {
	files := []string{
		"pkg/@a/x/package.json",
		"pkg/@a/x/src/Name.ts",
		"pkg/@a/x/src/a/B.ts",
		"pkg/@a/x/src/design-system/TaskWindow.viewmodels.ts",
		"pkg/@a/x/src/View.tsx",
		"pkg/@a/x/src/Module.mts",
		"pkg/@a/x/src/Pascal/Inner.ts",
		"pkg/@a/x/testing/src/X.ts",
		// Excluded.
		"pkg/@a/x/src/Types.d.ts",
		"pkg/@a/x/src/Types.d.mts",
		"pkg/@a/x/src/Name.test.ts",
		"pkg/@a/x/src/Name.spec.tsx",
		"pkg/@a/x/src/Name.test.unit.ts",
		"pkg/@a/x/src/internal/Hidden.ts",
		"pkg/@a/x/src/a/internal/Deep.ts",
		"pkg/@a/x/src/__tests__/T.ts",
		"pkg/@a/x/src/.cache/C.ts",
		"pkg/@a/x/src/main.ts",
		"pkg/@a/x/src/main-local.ts",
		"pkg/@a/x/src/Laws_EventLog.ts",
		"pkg/@a/x/src/Name.client.ts",
		"pkg/@a/x/src/Data.json",
		"pkg/@a/x/src/Script.js",
		"pkg/@a/x/src/Old.cts",
		"pkg/@a/x/src/internal/index.ts",
		"pkg/@a/x/src/Name.test.d.ts",
		"pkg/@a/x/lib/Outside.ts",
		"pkg/@a/x/testing/Flat.ts",
		// Another package.
		"pkg/@a/xy/src/Other.ts",
	}
	exports, err := DeriveExports("@a/x", "pkg/@a/x", defaultDerived(), files)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"./Name":                                "./src/Name.ts",
		"./a/B":                                 "./src/a/B.ts",
		"./design-system/TaskWindow.viewmodels": "./src/design-system/TaskWindow.viewmodels.ts",
		"./View":                                "./src/View.tsx",
		"./Module":                              "./src/Module.mts",
		"./Pascal/Inner":                        "./src/Pascal/Inner.ts",
		"./Name.client":                         "./src/Name.client.ts",
		"./testing/X":                           "./testing/src/X.ts",
	}
	if !reflect.DeepEqual(exports, want) {
		t.Fatalf("exports = %#v\nwant %#v", exports, want)
	}
}

func TestDeriveExportsHonoursDeclaredRootsAndExtras(t *testing.T) {
	reason := "JSX runtime"
	derived := contract.DerivedExports{
		Roots:                 map[string]string{"lib": "", "browser/src": "browser/web"},
		ExtraExports:          map[string]string{"./jsx-runtime": "./lib/Runtime.ts", "./ViewDOM/jsx-*": "./lib/jsx/*.ts"},
		ExportExceptionReason: &reason,
	}
	files := []string{"p/lib/Runtime.ts", "p/lib/jsx/dev.ts", "p/browser/src/Page.ts", "p/src/Ignored.ts"}
	exports, err := DeriveExports("p", "p", derived, files)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"./Runtime":          "./lib/Runtime.ts",
		"./browser/web/Page": "./browser/src/Page.ts",
		"./jsx-runtime":      "./lib/Runtime.ts",
		"./ViewDOM/jsx-*":    "./lib/jsx/*.ts",
	}
	if !reflect.DeepEqual(exports, want) {
		t.Fatalf("exports = %#v\nwant %#v", exports, want)
	}
}

func TestDeriveExportsRefusals(t *testing.T) {
	reason := "JSX runtime"
	for name, test := range map[string]struct {
		derived contract.DerivedExports
		files   []string
		want    []string
	}{
		"a key collision between extensions": {defaultDerived(), []string{"p/src/B.ts", "p/src/B.tsx"}, []string{`derived export "./B" is produced by both "./src/B.ts" and "./src/B.tsx"`, contract.DerivedRemedyCollision}},
		"a key collision between roots":      {defaultDerived(), []string{"p/src/testing/X.ts", "p/testing/src/X.ts"}, []string{`derived export "./testing/X"`}},
		"an index module":                    {defaultDerived(), []string{"p/src/index.ts"}, []string{"src/index.ts is a barrel", "no-public-barrels ADR", contract.DerivedRemedyBarrel}},
		"a nested index module":              {defaultDerived(), []string{"p/src/a/index.tsx"}, []string{"src/a/index.tsx is a barrel", contract.DerivedRemedyBarrel}},
		"a testing index module":             {defaultDerived(), []string{"p/testing/src/index.ts"}, []string{"testing/src/index.ts is a barrel", contract.DerivedRemedyBarrel}},
		"a snake_case directory segment":     {defaultDerived(), []string{"p/src/my_dir/Name.ts"}, []string{`src/my_dir/Name.ts lies in directory segment "my_dir"`, "neither lowercase-kebab nor PascalCase", `rename the directory (for example to "my-dir")`, contract.DerivedRemedyInternal}},
		"a camelCase directory segment":      {defaultDerived(), []string{"p/src/a/camelCase/Name.ts"}, []string{`directory segment "camelCase"`, `"camel-case"`}},
		"an extra export colliding with a derived one": {contract.DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./Name": "./src/Name.ts"}, ExportExceptionReason: &reason},
			[]string{"p/src/Name.ts"}, []string{`extraExports["./Name"] (declared exception: JSX runtime) collides with the derived export`}},
		"an extra export naming no file": {contract.DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./jsx-runtime": "./src/Missing.ts"}, ExportExceptionReason: &reason},
			[]string{"p/src/Name.ts"}, []string{`extraExports["./jsx-runtime"] (declared exception: JSX runtime) targets "./src/Missing.ts", which names no observed file`}},
		"an extra pattern export matching no file": {contract.DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./jsx-*": "./src/jsx/*.ts"}, ExportExceptionReason: &reason},
			[]string{"p/src/Name.ts", "p/src/jsx/.ts"}, []string{"names no observed file"}},
		"no module to export":                        {defaultDerived(), []string{"p/src/internal/Hidden.ts", "p/src/main.ts", "p/README.md"}, []string{"DerivedExports finds no module to export", "Node treats a package without exports as open"}},
		"a directory segment with no kebab spelling": {defaultDerived(), []string{"p/src/_/Name.ts"}, []string{`directory segment "_"`, "remedy: rename the directory, or"}},
		"nested roots":                               {contract.DerivedExports{Roots: map[string]string{"src": "", "src/a": "a"}}, nil, []string{`roots "src" and "src/a" nest`}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := DeriveExports("p", "p", test.derived, test.files)
			if err == nil {
				t.Fatal("derived exports were admitted")
			}
			for _, want := range append(test.want, "remedy: ", contract.DerivedExportsRule(test.derived.Roots)) {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error = %v, want %q", err, want)
				}
			}
		})
	}
}

// An excluded directory hides even a refused shape: an index module or a
// non-conforming directory segment under internal/ is implementation.
func TestDeriveExportsDoesNotRefuseInsideExcludedDirectories(t *testing.T) {
	files := []string{"p/src/Name.ts", "p/src/internal/index.ts", "p/src/internal/my_dir/Name.ts", "p/src/__tests__/index.ts", "p/src/my_dir/lower.ts", "p/src/my_dir/Name.test.ts", "p/src/index.test.ts", "p/src/index.d.ts", "p/src/index.browser.ts"}
	exports, err := DeriveExports("p", "p", defaultDerived(), files)
	if err != nil || !reflect.DeepEqual(exports, map[string]string{"./Name": "./src/Name.ts"}) {
		t.Fatalf("exports = %v, %v", exports, err)
	}
}

// Only the stem index is a barrel: Index.ts is an ordinary PascalCase module,
// and index.browser.ts is a non-conforming stem, excluded.
func TestDeriveExportsIndexStemScope(t *testing.T) {
	exports, err := DeriveExports("p", "p", defaultDerived(), []string{"p/src/Index.ts", "p/src/index.browser.ts"})
	if err != nil || !reflect.DeepEqual(exports, map[string]string{"./Index": "./src/Index.ts"}) {
		t.Fatalf("exports = %v, %v", exports, err)
	}
}

func TestExplainMissingDerivedExportTeachesTheConformingMove(t *testing.T) {
	files := []string{
		"src/Core.ts", "src/internal/Hidden.ts", "src/main.ts", "src/Laws_EventLog.ts", "src/Core.test.ts", "src/Types.d.ts",
		"src/__tests__/Helper.ts", "testing/Flat.ts", "testing/src/Kit.ts", "testing/src/Kit.test.ts", "lib/Other.ts",
	}
	for subpath, want := range map[string][]string{
		"./internal/Hidden":  {"src/internal/Hidden.ts is not public", contract.DerivedRemedyInternal},
		"./main":             {`src/main.ts has the non-conforming stem "main"`, contract.DerivedRemedyStem},
		"./Laws_EventLog":    {`non-conforming stem "Laws_EventLog"`, contract.DerivedRemedyStem},
		"./Core.test":        {"src/Core.test.ts is a test file", contract.DerivedRemedyTestFile},
		"./testing/Kit.test": {"testing/src/Kit.test.ts is a test file", contract.DerivedRemedyTestFile},
		"./Types":            {"src/Types.d.ts is a declaration file", contract.DerivedRemedyDeclaration},
		"./__tests__/Helper": {"src/__tests__/Helper.ts lies under __tests__/", contract.DerivedRemedyTesting},
		"./testing/Flat":     {"testing/Flat.ts lies outside the root testing/src/", contract.DerivedRemedyTesting},
		"./src/Core":         {`"./src/Core" names the file src/Core.ts rather than its export; import @a/core/Core instead`},
		"./src/Core.ts":      {"import @a/core/Core instead"},
		"./Core.ts":          {`"./Core.ts" names the file src/Core.ts`, "import @a/core/Core instead"},
		"./testing/src/Kit":  {"import @a/core/testing/Kit instead"},
		"./Retired":          {`no module of @a/core produces "./Retired"`},
		".":                  {"never exports the package root", "@a/core/Name"},
	} {
		got := ExplainMissingDerivedExport("@a/core", subpath, defaultDerived(), files)
		for _, fragment := range append(want, contract.DerivedExportsRule(defaultDerived().Roots)) {
			if !strings.Contains(got, fragment) {
				t.Errorf("%s: %s\nwant %q", subpath, got, fragment)
			}
		}
	}
	// A non-conforming stem is wanted public, so the remedy is the rename,
	// never internal/.
	if got := ExplainMissingDerivedExport("@a/core", "./main", defaultDerived(), files); strings.Contains(got, "internal/;") || strings.Contains(got, contract.DerivedRemedyInternal) {
		t.Fatalf("non-conforming stem remedy suggests internal/: %s", got)
	}
}
