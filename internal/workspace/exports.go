package workspace

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/phosphorco/workbench-go/internal/contract"
)

// Contract 0.15 derived exports. The rule is applied to the observed files of
// one package (the working tree minus gitignored files, as for 0.14 roles).
// Every refusal states the rule in one line and the conforming move for its
// case, so no package needs an exception.

var (
	// derivedExportStem is the repository shape rule for an exported module
	// stem: PascalCase, optionally followed by lowercase `.`- or `-`-joined
	// parts (`Name.viewmodels`, `Name-x`).
	derivedExportStem = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$`)
	// A directory between a root and an exported module is lowercase-kebab
	// or PascalCase.
	derivedExportKebab  = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	derivedExportPascal = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

// derivedModuleExtensions are the module files the rule exports.
var derivedModuleExtensions = []string{".tsx", ".mts", ".ts"}

// DeriveExports computes a package's exports map from its observed files.
// directory is the package's repository-relative directory; files are
// repository-relative and may include files of other packages, which are
// ignored.
func DeriveExports(name, directory string, derived contract.DerivedExports, files []string) (map[string]string, error) {
	rule := contract.DerivedExportsRule(derived.Roots)
	refuse := func(format string, arguments ...any) error {
		return fmt.Errorf("package %q: %s. %s", name, fmt.Sprintf(format, arguments...), rule)
	}
	roots := sortedMapKeys(derived.Roots)
	for _, root := range roots {
		for _, other := range roots {
			if root != other && contract.PathWithin(other, root) {
				return nil, refuse("derived export roots %q and %q nest; remedy: declare roots that do not nest, so each module belongs to one root", root, other)
			}
		}
	}
	exports := map[string]string{}
	for _, relative := range PackageFiles(directory, files) {
		for _, root := range roots {
			if !strings.HasPrefix(relative, root+"/") {
				continue
			}
			module := classifyDerivedModule(root, derived.Roots[root], strings.TrimPrefix(relative, root+"/"))
			switch module.kind {
			case derivedIndex:
				return nil, refuse("%s is a barrel, which the derived exports rule refuses (no-public-barrels ADR); remedy: %s", module.target[2:], contract.DerivedRemedyBarrel)
			case derivedBadDirectory:
				suggestion := ""
				if example := kebabCase(module.segment); derivedExportKebab.MatchString(example) {
					suggestion = fmt.Sprintf(" (for example to %q)", example)
				}
				return nil, refuse("%s lies in directory segment %q, which is neither lowercase-kebab nor PascalCase; remedy: rename the directory%s, or %s", module.target[2:], module.segment, suggestion, contract.DerivedRemedyInternal)
			case derivedExported:
			default:
				continue
			}
			if previous, exists := exports[module.key]; exists {
				return nil, refuse("derived export %q is produced by both %q and %q; remedy: %s, so each key names one module", module.key, previous, module.target, contract.DerivedRemedyCollision)
			}
			exports[module.key] = module.target
		}
	}
	if len(exports) == 0 {
		return nil, refuse("DerivedExports finds no module to export, and Node treats a package without exports as open; remedy: add the package's public modules under its roots (for example src/Name.ts), or keep an explicit exports mapping")
	}
	// The contract refuses extraExports without exportExceptionReason.
	extras := sortedMapKeys(derived.ExtraExports)
	reason := ""
	if derived.ExportExceptionReason != nil {
		reason = *derived.ExportExceptionReason
	}
	for _, key := range extras {
		target := derived.ExtraExports[key]
		if previous, exists := exports[key]; exists {
			return nil, refuse("extraExports[%q] (declared exception: %s) collides with the derived export of %q; remedy: remove the extra entry, which the rule already exports", key, reason, previous)
		}
		if !extraTargetExists(directory, target, files) {
			return nil, refuse("extraExports[%q] (declared exception: %s) targets %q, which names no observed file; remedy: point it at an existing module, or remove it", key, reason, target)
		}
		exports[key] = target
	}
	return exports, nil
}

// PackageFiles returns the files below directory, relative to it.
func PackageFiles(directory string, files []string) []string {
	prefix := directory + "/"
	if directory == "." || directory == "" {
		prefix = ""
	}
	relative := []string{}
	for _, file := range files {
		if strings.HasPrefix(file, prefix) {
			relative = append(relative, strings.TrimPrefix(file, prefix))
		}
	}
	return relative
}

type derivedModuleKind uint8

const (
	derivedNotModule derivedModuleKind = iota
	derivedDeclaration
	derivedExcludedDirectory
	derivedTest
	derivedIndex
	derivedBadStem
	derivedBadDirectory
	derivedExported
)

// derivedModule is one file under a root: what the rule does with it, the key
// it would have without any exclusion, and its target.
type derivedModule struct {
	kind    derivedModuleKind
	key     string
	target  string
	segment string
}

func classifyDerivedModule(root, keyPrefix, relative string) derivedModule {
	segments := strings.Split(relative, "/")
	file := segments[len(segments)-1]
	directories := segments[:len(segments)-1]
	extension := ""
	for _, candidate := range derivedModuleExtensions {
		if strings.HasSuffix(file, candidate) {
			extension = candidate
			break
		}
	}
	if extension == "" {
		return derivedModule{kind: derivedNotModule}
	}
	stem := strings.TrimSuffix(file, extension)
	parts := []string{}
	if keyPrefix != "" {
		parts = append(parts, keyPrefix)
	}
	parts = append(append(parts, directories...), stem)
	module := derivedModule{key: "./" + strings.Join(parts, "/"), target: "./" + root + "/" + relative}
	switch {
	case strings.HasSuffix(stem, ".d"):
		module.kind = derivedDeclaration
		return module
	case excludedDirectory(directories):
		module.kind = derivedExcludedDirectory
		return module
	case strings.Contains(stem+".", ".test.") || strings.Contains(stem+".", ".spec."):
		module.kind = derivedTest
		return module
	case stem == "index":
		module.kind = derivedIndex
		return module
	case !derivedExportStem.MatchString(stem):
		module.kind = derivedBadStem
		return module
	}
	for _, directory := range directories {
		if !derivedExportKebab.MatchString(directory) && !derivedExportPascal.MatchString(directory) {
			module.kind, module.segment = derivedBadDirectory, directory
			return module
		}
	}
	module.kind = derivedExported
	return module
}

func excludedDirectory(directories []string) bool {
	for _, directory := range directories {
		if directory == "internal" || directory == "__tests__" || strings.HasPrefix(directory, ".") {
			return true
		}
	}
	return false
}

// ExplainMissingDerivedExport is the remedy of a MissingExport into a package
// whose exports are derived: why the rule does not produce subpath, the
// conforming move, and the rule. packageFiles are relative to the package.
func ExplainMissingDerivedExport(name, subpath string, derived contract.DerivedExports, packageFiles []string) string {
	rule := contract.DerivedExportsRule(derived.Roots)
	if subpath == "." {
		return fmt.Sprintf("%s derives its exports and the rule never exports the package root %q; import a module subpath such as %s/Name. %s", name, ".", name, rule)
	}
	wanted := strings.TrimPrefix(subpath, "./")
	// An old-shape specifier names the file rather than its key: a root in
	// the path (@a/x/src/Core, @a/x/testing/src/Kit) or an extension
	// (@a/x/Core.ts). Re-derive the key and name it.
	if key, file, ok := oldShapeKey(wanted, derived, packageFiles); ok {
		return fmt.Sprintf("%q names the file %s rather than its export; import %s%s instead. %s", subpath, file, name, strings.TrimPrefix(key, "."), rule)
	}
	for _, root := range sortedMapKeys(derived.Roots) {
		for _, relative := range packageFiles {
			if !strings.HasPrefix(relative, root+"/") {
				continue
			}
			module := classifyDerivedModule(root, derived.Roots[root], strings.TrimPrefix(relative, root+"/"))
			if module.kind == derivedNotModule || !derivedKeyNames(module, subpath) {
				continue
			}
			file := root + "/" + strings.TrimPrefix(relative, root+"/")
			switch module.kind {
			case derivedExcludedDirectory:
				if hasSegment(file, "__tests__") {
					return fmt.Sprintf("%s lies under __tests__/, so it is not public; %s. %s", file, contract.DerivedRemedyTesting, rule)
				}
				return fmt.Sprintf("%s is not public (it lies under internal/ or a dot-directory); import a public module of %s instead; %s, and move one that should be public out of it. %s", file, name, contract.DerivedRemedyInternal, rule)
			case derivedDeclaration:
				return fmt.Sprintf("%s is a declaration file; %s. %s", file, contract.DerivedRemedyDeclaration, rule)
			case derivedTest:
				return fmt.Sprintf("%s is a test file; %s. %s", file, contract.DerivedRemedyTestFile, rule)
			case derivedBadStem:
				return fmt.Sprintf("%s has the non-conforming stem %q; to make it public, %s. %s", file, path.Base(module.key), contract.DerivedRemedyStem, rule)
			}
		}
	}
	// A module outside every root, where the root's key prefix names it
	// (./testing/X from testing/X.ts beside testing/src/).
	for _, root := range sortedMapKeys(derived.Roots) {
		prefix := derived.Roots[root]
		if prefix == "" || !strings.HasPrefix(wanted, prefix+"/") {
			continue
		}
		for _, extension := range derivedModuleExtensions {
			outside := prefix + "/" + strings.TrimPrefix(wanted, prefix+"/") + extension
			for _, relative := range packageFiles {
				if relative == outside && !strings.HasPrefix(relative, root+"/") {
					remedy := contract.DerivedRemedyTesting
					if prefix != "testing" {
						remedy = "put the module under " + root + "/"
					}
					return fmt.Sprintf("%s lies outside the root %s/; %s. %s", outside, root, remedy, rule)
				}
			}
		}
	}
	return fmt.Sprintf("no module of %s produces %q (a retired or misspelled path); import one of its exported modules, or add the module under a root. %s", name, subpath, rule)
}

// oldShapeKey finds the exported module that a file-shaped subpath names.
func oldShapeKey(wanted string, derived contract.DerivedExports, packageFiles []string) (string, string, bool) {
	candidates := []string{wanted}
	for _, extension := range derivedModuleExtensions {
		if strings.HasSuffix(wanted, extension) {
			candidates = append(candidates, strings.TrimSuffix(wanted, extension))
		}
	}
	for _, root := range sortedMapKeys(derived.Roots) {
		for _, relative := range packageFiles {
			if !strings.HasPrefix(relative, root+"/") {
				continue
			}
			module := classifyDerivedModule(root, derived.Roots[root], strings.TrimPrefix(relative, root+"/"))
			if module.kind != derivedExported {
				continue
			}
			withoutExtension := strings.TrimPrefix(module.target, "./")
			for _, extension := range derivedModuleExtensions {
				withoutExtension = strings.TrimSuffix(withoutExtension, extension)
			}
			keyPath := strings.TrimPrefix(module.key, "./")
			for index, candidate := range candidates {
				if candidate == strings.TrimPrefix(module.target, "./") || candidate == withoutExtension || index > 0 && candidate == keyPath {
					return module.key, relative, true
				}
			}
		}
	}
	return "", "", false
}

// derivedKeyNames reports whether module's key, ignoring a test or
// declaration suffix of its stem, is subpath.
func derivedKeyNames(module derivedModule, subpath string) bool {
	if module.key == subpath {
		return true
	}
	for _, suffix := range []string{".d", ".test", ".spec"} {
		if strings.TrimSuffix(module.key, suffix) == subpath {
			return true
		}
	}
	return false
}

func hasSegment(file, segment string) bool {
	for _, value := range strings.Split(file, "/") {
		if value == segment {
			return true
		}
	}
	return false
}

// kebabCase suggests a lowercase-kebab spelling of a directory segment.
func kebabCase(segment string) string {
	var builder strings.Builder
	for index, character := range segment {
		switch {
		case character >= 'A' && character <= 'Z':
			if index > 0 && !strings.HasSuffix(builder.String(), "-") {
				builder.WriteByte('-')
			}
			builder.WriteRune(character + ('a' - 'A'))
		case character >= 'a' && character <= 'z' || character >= '0' && character <= '9':
			builder.WriteRune(character)
		default:
			if builder.Len() > 0 && !strings.HasSuffix(builder.String(), "-") {
				builder.WriteByte('-')
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}

// extraTargetExists reports whether an extra export target names an observed
// file of the package; a target with one "*" must match at least one.
func extraTargetExists(directory, target string, files []string) bool {
	relative := strings.TrimPrefix(target, "./")
	star := strings.Index(relative, "*")
	for _, candidate := range PackageFiles(directory, files) {
		if star < 0 {
			if candidate == relative {
				return true
			}
			continue
		}
		head, tail := relative[:star], relative[star+1:]
		if len(candidate) > len(head)+len(tail) && strings.HasPrefix(candidate, head) && strings.HasSuffix(candidate, tail) {
			return true
		}
	}
	return false
}
