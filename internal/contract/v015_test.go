package contract

import (
	"reflect"
	"strings"
	"testing"
)

func TestPackagePolicyDecodesBothExportForms(t *testing.T) {
	declaration, err := DecodeRepositoryDeclaration([]byte(`{"packages":{
		"explicit":{"exports":{"./A":"./src/A.ts"}},
		"empty":{"exports":{}},
		"derived":{"exports":{"roots":{"src":"","testing/src":"testing"},"extraExports":{"./jsx-runtime":"./src/V.ts"},"exportExceptionReason":"JSX runtime"}}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := declaration.Packages["explicit"]; !reflect.DeepEqual(got.Exports, map[string]string{"./A": "./src/A.ts"}) || got.DerivedExports != nil {
		t.Fatalf("explicit = %#v", got)
	}
	if got := declaration.Packages["empty"]; len(got.Exports) != 0 || got.DerivedExports != nil {
		t.Fatalf("empty = %#v", got)
	}
	derived := declaration.Packages["derived"]
	if derived.Exports != nil || derived.DerivedExports == nil ||
		!reflect.DeepEqual(derived.DerivedExports.Roots, map[string]string{"src": "", "testing/src": "testing"}) ||
		derived.DerivedExports.ExtraExports["./jsx-runtime"] != "./src/V.ts" || *derived.DerivedExports.ExportExceptionReason != "JSX runtime" {
		t.Fatalf("derived = %#v %#v", derived, derived.DerivedExports)
	}
}

func TestPackagePolicyDecodingStaysStrict(t *testing.T) {
	for name, encoded := range map[string]string{
		"an unknown package field": `{"packages":{"p":{"bogus":1}}}`,
		"an unknown derived field": `{"packages":{"p":{"exports":{"roots":{},"bogus":1}}}}`,
		"a non-string export":      `{"packages":{"p":{"exports":{"./A":1}}}}`,
		"a non-object exports":     `{"packages":{"p":{"exports":"./src/A.ts"}}}`,
	} {
		if _, err := DecodeRepositoryDeclaration([]byte(encoded)); err == nil {
			t.Errorf("%s was admitted", name)
		}
	}
}

func TestDerivedExportsValidation(t *testing.T) {
	reason, empty := "JSX runtime", " "
	for name, test := range map[string]struct {
		derived DerivedExports
		want    string
	}{
		"extras without a reason":    {DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./jsx-runtime": "./src/V.ts"}}, "admitted only for an explicitly declared exception, such as the @phosphor/mvvm JSX runtime"},
		"extras with a blank reason": {DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./jsx-runtime": "./src/V.ts"}, ExportExceptionReason: &empty}, "require exportExceptionReason"},
		"a reason without extras":    {DerivedExports{Roots: map[string]string{"src": ""}, ExportExceptionReason: &reason}, "declared without extraExports"},
		"nested roots":               {DerivedExports{Roots: map[string]string{"src": "", "src/a": "a"}}, "nest"},
		"a root with a dot segment":  {DerivedExports{Roots: map[string]string{".hidden": ""}}, `exports root ".hidden"`},
		"a prefix with a parent":     {DerivedExports{Roots: map[string]string{"src": "../x"}}, `prefix "../x"`},
		"an extra key outside ./":    {DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"jsx": "./src/V.ts"}, ExportExceptionReason: &reason}, `extraExports["jsx"]`},
		"an extra target escaping":   {DerivedExports{Roots: map[string]string{"src": ""}, ExtraExports: map[string]string{"./jsx": "./../V.ts"}, ExportExceptionReason: &reason}, "stay inside the package"},
	} {
		t.Run(name, func(t *testing.T) {
			derived := test.derived
			err := PackagePolicy{DerivedExports: &derived}.ValidateDerivedExports()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
	derived := DerivedExports{Roots: map[string]string{"src": ""}}
	if err := (PackagePolicy{DerivedExports: &derived, Exports: map[string]string{"./A": "./src/A.ts"}}).ValidateDerivedExports(); err == nil {
		t.Fatal("both forms were admitted")
	}
	valid := DerivedExports{Roots: map[string]string{"src": "", "testing/src": "testing"}, ExtraExports: map[string]string{"./ViewDOM/jsx-*": "./src/ViewDOM.ts"}, ExportExceptionReason: &reason}
	if err := (PackagePolicy{DerivedExports: &valid}).ValidateDerivedExports(); err != nil {
		t.Fatal(err)
	}
}
