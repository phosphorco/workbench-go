package setup

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/phosphorco/workbench-go/internal/contract"
	"github.com/phosphorco/workbench-go/internal/tsfiles"
	"github.com/phosphorco/workbench-go/internal/workspace"
)

// TestDifferentialObservationDump writes the file set Workbench observes for
// every role, standalone project and base of an in-place repository, for the
// acceptance gate's comparison with TypeScript's own parseJsonConfigFileContent.
// It runs only when WORKBENCH_DIFFERENTIAL_ROOT names a checkout.
func TestDifferentialObservationDump(t *testing.T) {
	root, output := os.Getenv("WORKBENCH_DIFFERENTIAL_ROOT"), os.Getenv("WORKBENCH_DIFFERENTIAL_OUT")
	if root == "" || output == "" {
		t.Skip("WORKBENCH_DIFFERENTIAL_ROOT and WORKBENCH_DIFFERENTIAL_OUT unset")
	}
	ctx := context.Background()
	toolchain := NewToolchain(requireEvaluator(t), requireBun(t))
	version, err := InPlaceContractVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := loadInPlaceDeclaration(ctx, root, "phosphorco/monorepo", version, toolchain)
	if err != nil {
		t.Fatal(err)
	}
	files, err := repositoryFiles(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	tree := newLayoutTree(root, files)
	input, _, err := layoutInput(ctx, toolchain.Bun, tree, root, version, declaration)
	if err != nil {
		t.Fatal(err)
	}
	observed := map[string][]string{}
	for _, pkg := range input.Packages {
		for _, role := range pkg.Roles {
			observed[role.Config] = sourcesOnly(role.Files)
		}
	}
	for _, project := range input.Projects {
		observed[project.Config] = sourcesOnly(project.Files)
	}
	for _, base := range input.Bases {
		directory := cleanRelative(base.Directory)
		spec := tsfiles.Spec{Directory: directory}
		if base.Include != nil {
			spec.Include = resolvePatterns(*base.Include, base.Directory, base.Directory)
		}
		if base.Exclude != nil {
			spec.Exclude = resolvePatterns(*base.Exclude, base.Directory, base.Directory)
		}
		selected, err := tsfiles.Select(spec, tree.files)
		if err != nil {
			t.Fatal(err)
		}
		observed[workspace.BaseFile(base.Directory)] = sourcesOnly(selected)
	}
	encoded, err := json.MarshalIndent(observed, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
}

func sourcesOnly(files []string) []string {
	result := []string{}
	for _, file := range files {
		if tsfiles.HasSourceExtension(file) {
			result = append(result, file)
		}
	}
	sort.Strings(result)
	return result
}

// TestDerivedExportsDump writes, for every package of an in-place repository,
// its declared exports and the exports the 0.15 rule derives (default roots)
// from the working tree minus gitignored files, or the rule's refusal. The
// acceptance gate compares them. It runs only when WORKBENCH_DERIVED_ROOT and
// WORKBENCH_DERIVED_OUT are set.
func TestDerivedExportsDump(t *testing.T) {
	root, output := os.Getenv("WORKBENCH_DERIVED_ROOT"), os.Getenv("WORKBENCH_DERIVED_OUT")
	if root == "" || output == "" {
		t.Skip("WORKBENCH_DERIVED_ROOT and WORKBENCH_DERIVED_OUT unset")
	}
	ctx := context.Background()
	toolchain := NewToolchain(requireEvaluator(t), requireBun(t))
	version, err := InPlaceContractVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := loadInPlaceDeclaration(ctx, root, "phosphorco/monorepo", version, toolchain)
	if err != nil {
		t.Fatal(err)
	}
	files, err := repositoryFiles(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		Package   string            `json:"package"`
		Directory string            `json:"directory"`
		Declared  map[string]string `json:"declared"`
		Derived   map[string]string `json:"derived"`
		Refusal   string            `json:"refusal,omitempty"`
	}
	entries := []entry{}
	for _, name := range sortedKeysOf(declaration.Packages) {
		policy := declaration.Packages[name]
		value := entry{Package: name, Directory: policy.Directory, Declared: policy.Exports}
		derived, err := workspace.DeriveExports(name, policy.Directory, contract.DerivedExports{Roots: contract.DefaultDerivedExportRoots()}, files)
		if err != nil {
			value.Refusal = err.Error()
		}
		value.Derived = derived
		entries = append(entries, value)
	}
	encoded, err := json.MarshalIndent(entries, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
