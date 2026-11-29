package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Contract 0.15 derived exports. Only 0.15 declarations render a
// DerivedExports value for `exports`; earlier contracts always render the
// explicit mapping.

// DerivedExports derives a package's exports from its module files.
type DerivedExports struct {
	// Roots maps a package-relative root directory to the key prefix of the
	// modules under it ("" for none).
	Roots map[string]string `json:"roots"`
	// ExtraExports are explicit entries admitted only for a declared
	// exception.
	ExtraExports          map[string]string `json:"extraExports"`
	ExportExceptionReason *string           `json:"exportExceptionReason,omitempty"`
}

// UnmarshalJSON decodes `exports` as either form. A DerivedExports value
// always renders its `roots`, which is never a valid export key, so the two
// forms cannot be confused.
func (policy *PackagePolicy) UnmarshalJSON(encoded []byte) error {
	type plain PackagePolicy
	var value struct {
		plain
		Exports json.RawMessage `json:"exports"`
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*policy = PackagePolicy(value.plain)
	policy.Exports, policy.DerivedExports = nil, nil
	if len(value.Exports) == 0 || bytes.Equal(bytes.TrimSpace(value.Exports), []byte("null")) {
		return nil
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(value.Exports, &probe); err != nil {
		return fmt.Errorf("exports: %w", err)
	}
	if _, derived := probe["roots"]; derived {
		var derivedExports DerivedExports
		inner := json.NewDecoder(bytes.NewReader(value.Exports))
		inner.DisallowUnknownFields()
		if err := inner.Decode(&derivedExports); err != nil {
			return fmt.Errorf("exports: %w", err)
		}
		policy.DerivedExports = &derivedExports
		return nil
	}
	var explicit map[string]string
	if err := json.Unmarshal(value.Exports, &explicit); err != nil {
		return fmt.Errorf("exports: %w", err)
	}
	policy.Exports = explicit
	return nil
}

// ValidateDerivedExports checks the derived form independently of the Pkl
// schema.
func (policy PackagePolicy) ValidateDerivedExports() error {
	derived := policy.DerivedExports
	if derived == nil {
		return nil
	}
	if len(policy.Exports) != 0 {
		return fmt.Errorf("exports is either an explicit mapping or DerivedExports, not both")
	}
	roots := sortedKeys(derived.Roots)
	if len(roots) == 0 {
		return fmt.Errorf("DerivedExports declares no roots, so it would export nothing, and Node treats a package without exports as open; remedy: keep the default roots (src and testing/src), or name the roots that hold the package's public modules. %s", DerivedExportsRule(DefaultDerivedExportRoots()))
	}
	for _, root := range roots {
		if err := ValidatePackagePath(root); err != nil {
			return fmt.Errorf("exports root %q: %w", root, err)
		}
		if prefix := derived.Roots[root]; prefix != "" {
			if err := ValidatePackagePath(prefix); err != nil {
				return fmt.Errorf("exports root %q prefix %q: %w", root, prefix, err)
			}
		}
		for _, other := range roots {
			if other != root && PathWithin(other, root) {
				return fmt.Errorf("exports roots %q and %q nest; remedy: declare roots that do not nest, so each module belongs to one root. %s", root, other, DerivedExportsRule(derived.Roots))
			}
		}
	}
	extras := sortedKeys(derived.ExtraExports)
	reason := derived.ExportExceptionReason
	if len(extras) != 0 && (reason == nil || strings.TrimSpace(*reason) == "") {
		return fmt.Errorf("extraExports %s require exportExceptionReason: extraExports are admitted only for an explicitly declared exception, such as the @phosphor/mvvm JSX runtime (./jsx-runtime, ./jsx-dev-runtime); remedy: make the module conform so the rule exports it (%s; %s; %s) and remove the extra entry. %s", quotedList(extras), DerivedRemedyStem, DerivedRemedyTesting, DerivedRemedyInternal, DerivedExportsRule(derived.Roots))
	}
	if len(extras) == 0 && reason != nil {
		return fmt.Errorf("exportExceptionReason is declared without extraExports; remedy: remove it, or declare the exceptional extraExports it explains")
	}
	for _, key := range extras {
		if err := validatePackageExportEntry(key, derived.ExtraExports[key]); err != nil {
			return fmt.Errorf("extraExports[%q]: %w", key, err)
		}
	}
	return nil
}

func validatePackageExportEntry(key, target string) error {
	if key != "." && (len(key) <= 2 || !strings.HasPrefix(key, "./") || strings.Contains(key, "..")) {
		return fmt.Errorf("key must be \".\" or start with \"./\" without \"..\"")
	}
	if len(target) <= 2 || !strings.HasPrefix(target, "./") || strings.Contains(target, "\\") || strings.Contains(target, "../") {
		return fmt.Errorf("target %q must start with \"./\" and stay inside the package", target)
	}
	return nil
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = fmt.Sprintf("%q", value)
	}
	sort.Strings(quoted)
	return strings.Join(quoted, ", ")
}

// DefaultDerivedExportRoots is the Pkl default of DerivedExports.roots.
func DefaultDerivedExportRoots() map[string]string {
	return map[string]string{"src": "", "testing/src": "testing"}
}

// The conforming moves a derived-exports refusal teaches.
const (
	DerivedRemedyInternal = "move a module that should not be public under internal/"
	DerivedRemedyStem     = "rename the file to Name.ts, Name.viewmodels.ts or Name-x.ts"
	DerivedRemedyBarrel   = "delete index.* and import the modules directly"
	DerivedRemedyTesting  = "put testing helpers under testing/src/"
	// DerivedRemedyDeclaration and DerivedRemedyTestFile explain files the
	// rule never exports.
	DerivedRemedyDeclaration = "a declaration file is never exported; if it is a module, rename it to Name.ts"
	DerivedRemedyTestFile    = "test files are never exported; move what other packages need into a non-test module (Name.ts) under testing/src/"
	DerivedRemedyCollision   = "rename one of the files"
)

// DerivedExportsRule states the derived-exports rule for roots in one line.
func DerivedExportsRule(roots map[string]string) string {
	parts := []string{}
	for _, root := range sortedKeys(roots) {
		key := "./<path>"
		if prefix := roots[root]; prefix != "" {
			key = "./" + prefix + "/<path>"
		}
		parts = append(parts, fmt.Sprintf("under %s/ as %s", root, key))
	}
	where := "under no root"
	if len(parts) != 0 {
		where = strings.Join(parts, " and ")
	}
	return "Derived exports rule: each .ts, .tsx or .mts module is exported " + where +
		", except declaration files (*.d.ts, *.d.tsx, *.d.mts), test files (*.test.*, *.spec.*) and anything under internal/, __tests__/ or a dot-directory; " +
		"its stem must match ^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$ (PascalCase, then optional lowercase parts joined by . or -: Name, Name.viewmodels, Name-x), " +
		"each directory between the root and the module is lowercase-kebab or PascalCase, and a module whose stem is exactly index is a refused barrel."
}
