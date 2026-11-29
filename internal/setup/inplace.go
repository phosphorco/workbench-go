package setup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/phosphorco/workbench-go/internal/contract"
	"github.com/phosphorco/workbench-go/internal/evaluate"
	workbenchversion "github.com/phosphorco/workbench-go/internal/version"
	"github.com/phosphorco/workbench-go/internal/workspace"
)

const (
	localV0140InPlaceSubjectURI = "workbench-contract:/0.14.0/InPlaceSubject.pkl"
	localV0150InPlaceSubjectURI = "workbench-contract:/0.15.0/InPlaceSubject.pkl"
	inPlaceSubjectFile          = "InPlaceSubject.pkl"
)

type inPlaceEvaluator interface {
	EvaluateInPlaceSubject(context.Context, []byte, evaluate.Contract) (contract.InPlaceSubject, error)
	EvaluateRepositoryDeclaration(context.Context, []byte, evaluate.Contract) (contract.Declaration, error)
	EvaluatePackageScopeDeclarationV030(context.Context, []byte, evaluate.Contract) (contract.Declaration, error)
}

// IsInPlace reports whether root's workbench-subject.pkl amends the
// InPlaceSubject contract.
func IsInPlace(root string) (bool, error) {
	source, err := os.ReadFile(filepath.Join(root, "workbench-subject.pkl"))
	if err != nil {
		return false, fmt.Errorf("read workbench-subject.pkl: %w", err)
	}
	filename, err := amendedFilename(source)
	if err != nil {
		return false, err
	}
	return filename == inPlaceSubjectFile, nil
}

// InPlaceContractVersion is the contract version of root's InPlaceSubject.
// Its Repository declarations and commit plans must name the same version.
func InPlaceContractVersion(root string) (string, error) {
	source, err := os.ReadFile(filepath.Join(root, "workbench-subject.pkl"))
	if err != nil {
		return "", fmt.Errorf("read workbench-subject.pkl: %w", err)
	}
	_, version, err := inPlaceSubjectSchema(source)
	return version, err
}

// inPlaceSubjectSchema selects the InPlaceSubject contract. The schema is
// unchanged since 0.14.0, so both versions name the same local contract; the
// released 0.14.0 URI evaluates the published package.
func inPlaceSubjectSchema(source []byte) (evaluate.Contract, string, error) {
	match := amendsPattern.FindSubmatch(source)
	if match == nil {
		return evaluate.Contract{}, "", fmt.Errorf("Pkl source must begin with amends")
	}
	uri := string(match[1])
	switch uri {
	case localV0140InPlaceSubjectURI:
		value, err := evaluate.LocalContract(uri, localInPlaceSubjectContract)
		return value, "0.14.0", err
	case localV0150InPlaceSubjectURI:
		value, err := evaluate.LocalContract(uri, localInPlaceSubjectContract)
		return value, "0.15.0", err
	}
	for _, candidate := range []struct{ coordinate, version string }{
		{"0.14.0", "0.14.0"},
		{workbenchversion.ReleaseCoordinate, workbenchversion.CurrentContractVersion},
	} {
		released := "package://github.com/phosphorco/workbench-go/releases/download/" + candidate.coordinate + "/workbench@" + candidate.version + "#/" + inPlaceSubjectFile
		if uri == released && supportsRoles(candidate.version) {
			value, err := evaluate.ReleasedContract(uri)
			return value, candidate.version, err
		}
	}
	return evaluate.Contract{}, "", fmt.Errorf("InPlaceSubject %q is not a 0.14.0 or 0.15.0 contract; an in-place Workbench requires contract 0.14.0 or 0.15.0", uri)
}

// CheckReport is the read-only comparison of every owned file.
type CheckReport struct {
	Repository string                 `json:"repository"`
	Owned      int                    `json:"ownedFiles"`
	Differing  []FileDifference       `json:"differing"`
	Missing    []string               `json:"missing"`
	Extra      []string               `json:"extra"`
	Notes      []workspace.Note       `json:"notes"`
	Graph      workspace.GraphSummary `json:"graph"`
}

// FileDifference is one owned file whose bytes differ from the projection.
type FileDifference struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
}

// Equal reports whether every owned file equals the projection.
func (report CheckReport) Equal() bool {
	return len(report.Differing) == 0 && len(report.Missing) == 0 && len(report.Extra) == 0
}

// inPlaceState is a computed in-place projection and its owned-file set.
type inPlaceState struct {
	root       string
	github     string
	version    string
	subject    contract.InPlaceSubject
	projection workspace.LayoutProjection
	owned      []string
}

// CheckInPlace computes the in-place projection and compares it with the
// working tree without writing anything or running any reconciler.
func CheckInPlace(ctx context.Context, root string, toolchain Toolchain) (CheckReport, error) {
	state, err := computeInPlace(ctx, root, toolchain)
	if err != nil {
		return CheckReport{}, err
	}
	return state.compare()
}

// InPlaceAdmissionState is what an in-place commit admits: the check report,
// the owned paths and the projected bytes of each rendered owned file.
type InPlaceAdmissionState struct {
	Report   CheckReport
	Owned    map[string]bool
	Contents map[string][]byte
}

// InPlaceAdmission checks the working tree without writing anything and
// returns what an in-place commit may admit.
func InPlaceAdmission(ctx context.Context, root string, toolchain Toolchain) (InPlaceAdmissionState, error) {
	state, err := computeInPlace(ctx, root, toolchain)
	if err != nil {
		return InPlaceAdmissionState{}, err
	}
	report, err := state.compare()
	if err != nil {
		return InPlaceAdmissionState{}, err
	}
	owned := make(map[string]bool, len(state.owned))
	for _, path := range state.owned {
		owned[path] = true
	}
	return InPlaceAdmissionState{Report: report, Owned: owned, Contents: state.projection.Files}, nil
}

// runInPlace writes the owned files that differ, deletes extra owned files and
// installs only when the Subject declares it, with a frozen lockfile. It never
// overwrites or deletes an owned file with uncommitted changes.
func runInPlace(ctx context.Context, root string, toolchain Toolchain) (Result, error) {
	state, err := computeInPlace(ctx, root, toolchain)
	if err != nil {
		return Result{}, err
	}
	report, err := state.compare()
	if err != nil {
		return Result{}, err
	}
	writes := []string{}
	for _, difference := range report.Differing {
		writes = append(writes, difference.Path)
	}
	writes = append(writes, report.Missing...)
	dirty, err := uncommittedPaths(ctx, state.root)
	if err != nil {
		return Result{}, err
	}
	refused := []string{}
	for _, relative := range append(append([]string{}, writes...), report.Extra...) {
		if dirty[relative] {
			refused = append(refused, relative)
		}
	}
	if len(refused) != 0 {
		sort.Strings(refused)
		return Result{}, fmt.Errorf("Workbench-owned files have uncommitted changes and differ from the projection: %s; remedy: commit, stash or discard them, then run setup again", strings.Join(refused, ", "))
	}
	changed := []string{}
	for _, relative := range writes {
		if err := writeOwnedFile(state.root, relative, state.projection.Files[relative]); err != nil {
			return Result{}, err
		}
		changed = append(changed, relative)
	}
	for _, relative := range report.Extra {
		if err := requireNoSymlink(state.root, relative); err != nil {
			return Result{}, err
		}
		if err := os.Remove(filepath.Join(state.root, filepath.FromSlash(relative))); err != nil {
			return Result{}, fmt.Errorf("delete extra owned file %q: %w", relative, err)
		}
		changed = append(changed, relative)
	}
	sort.Strings(changed)
	if state.subject.Install {
		command := exec.CommandContext(ctx, toolchain.Bun, "install", "--frozen-lockfile", "--ignore-scripts")
		command.Dir = state.root
		command.Env = os.Environ()
		if output, err := command.CombinedOutput(); err != nil {
			return Result{}, fmt.Errorf("setup wrote %d owned file(s) (%s), then install with a frozen lockfile failed: %w: %s; remedy: run bun install to update bun.lock for the new manifests and commit it, or set install = false", len(changed), strings.Join(changed, ", "), err, strings.TrimSpace(string(output)))
		}
	}
	return Result{
		Resources:       []Resource{{Identity: state.github, GitHub: state.github, CanonicalPath: ".", Shape: contract.ResourceShape{Kind: contract.RepositoryShape}}},
		ChangedPaths:    changed,
		ContractVersion: state.version,
	}, nil
}

// uncommittedPaths returns every path git status reports: modified, staged,
// deleted, renamed (both sides) or untracked.
func uncommittedPaths(ctx context.Context, root string) (map[string]bool, error) {
	command := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	command.Dir = root
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("observe uncommitted changes: %w", err)
	}
	result := map[string]bool{}
	entries := strings.Split(string(output), "\x00")
	for index := 0; index < len(entries); index++ {
		entry := entries[index]
		if len(entry) < 4 {
			continue
		}
		result[entry[3:]] = true
		if strings.ContainsAny(entry[:2], "RC") && index+1 < len(entries) {
			index++
			result[entries[index]] = true
		}
	}
	return result, nil
}

// requireNoSymlink refuses an owned path any of whose existing components is
// a symlink or, before the last, not a directory. Missing components are
// fine: setup creates them.
func requireNoSymlink(root, relative string) error {
	current := root
	segments := strings.Split(relative, "/")
	for index, segment := range segments {
		current = filepath.Join(current, segment)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("Workbench-owned %q reaches a symlink at %q; owned paths must stay inside the checkout without symlinks", relative, strings.Join(segments[:index+1], "/"))
		}
		if index < len(segments)-1 && !info.IsDir() {
			return fmt.Errorf("Workbench-owned %q: %q is not a directory", relative, strings.Join(segments[:index+1], "/"))
		}
		if index == len(segments)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("Workbench-owned %q is not a regular file", relative)
		}
	}
	return nil
}

// writeOwnedFile writes through a temporary file and a rename in the same
// directory, after refusing symlinks on the path.
func writeOwnedFile(root, relative string, contents []byte) error {
	if err := requireNoSymlink(root, relative); err != nil {
		return err
	}
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create parent for %q: %w", relative, err)
	}
	if err := requireNoSymlink(root, relative); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(target), ".workbench-owned-*")
	if err != nil {
		return fmt.Errorf("write owned file %q: %w", relative, err)
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(contents); err != nil {
		temporary.Close()
		return fmt.Errorf("write owned file %q: %w", relative, err)
	}
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return fmt.Errorf("write owned file %q: %w", relative, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("write owned file %q: %w", relative, err)
	}
	if err := os.Rename(temporary.Name(), target); err != nil {
		return fmt.Errorf("write owned file %q: %w", relative, err)
	}
	return nil
}

func computeInPlace(ctx context.Context, root string, toolchain Toolchain) (*inPlaceState, error) {
	if toolchain.Evaluator == nil {
		return nil, fmt.Errorf("setup evaluator is absent")
	}
	if toolchain.Bun == "" {
		return nil, fmt.Errorf("setup Bun executable is absent")
	}
	evaluator, ok := toolchain.Evaluator.(inPlaceEvaluator)
	if !ok {
		return nil, fmt.Errorf("an in-place Workbench requires an explicitly configured Pkl evaluator")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workbench root: %w", err)
	}
	subjectSource, err := os.ReadFile(filepath.Join(root, "workbench-subject.pkl"))
	if err != nil {
		return nil, fmt.Errorf("read workbench-subject.pkl: %w", err)
	}
	schema, version, err := inPlaceSubjectSchema(subjectSource)
	if err != nil {
		return nil, err
	}
	subject, err := evaluator.EvaluateInPlaceSubject(ctx, subjectSource, schema)
	if err != nil {
		return nil, err
	}
	github, err := contract.GitHubIdentity(subject.Entrypoint)
	if err != nil {
		return nil, err
	}
	if err := requireInPlaceCheckout(root, github); err != nil {
		return nil, err
	}
	declaration, err := loadInPlaceDeclaration(ctx, root, github, version, toolchain)
	if err != nil {
		return nil, err
	}
	files, err := repositoryFiles(ctx, root)
	if err != nil {
		return nil, err
	}
	tracked, err := trackedFiles(ctx, root)
	if err != nil {
		return nil, err
	}
	tree := newLayoutTree(root, files)
	input, notes, err := layoutInput(ctx, toolchain.Bun, tree, root, version, declaration)
	if err != nil {
		return nil, err
	}
	projection, err := workspace.BuildLayout(input)
	if err != nil {
		return nil, fmt.Errorf("build workspace projection: %w", err)
	}
	projection.Notes = append(notes, projection.Notes...)
	owned, err := ownedFiles(tracked, input, projection)
	if err != nil {
		return nil, err
	}
	return &inPlaceState{
		root: root, github: github, version: version, subject: subject, projection: projection,
		owned: owned,
	}, nil
}

// requireInPlaceCheckout proves root is the top of a checkout whose origin
// names the entrypoint. Git is only read.
func requireInPlaceCheckout(root, github string) error {
	top, err := runSetupGit(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("an in-place Workbench must be the top of a Git checkout: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	realTop, err := filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil {
		return err
	}
	if filepath.Clean(realRoot) != filepath.Clean(realTop) {
		return fmt.Errorf("an in-place Workbench must be the top of its checkout %s, not %s", realTop, realRoot)
	}
	urls, err := runSetupGit(root, "config", "--get-all", "remote.origin.url")
	if err != nil {
		return fmt.Errorf("read the checkout's origin: %w", err)
	}
	pushURLs, _ := runSetupGit(root, "config", "--get-all", "remote.origin.pushurl")
	for _, remote := range append(nonEmptyLines(urls), nonEmptyLines(pushURLs)...) {
		identity, err := contract.GitHubRemoteIdentity(remote)
		if err != nil {
			return fmt.Errorf("origin URL %q: %w", remote, err)
		}
		if identity != github {
			return fmt.Errorf("origin URL %q names %s but the InPlaceSubject entrypoint names %s; every origin fetch and push URL must name the entrypoint; remedy: run setup in a checkout of the entrypoint or correct the entrypoint", remote, identity, github)
		}
	}
	return nil
}

func nonEmptyLines(value string) []string {
	lines := []string{}
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func loadInPlaceDeclaration(ctx context.Context, root, github, subjectVersion string, toolchain Toolchain) (contract.Declaration, error) {
	encoded, err := readRealFileWithin(root, "workbench.pkl")
	if err != nil {
		return contract.Declaration{}, fmt.Errorf("read workbench.pkl: %w", err)
	}
	filename, err := amendedFilename(encoded)
	if err != nil {
		return contract.Declaration{}, err
	}
	if filename != "Repository.pkl" {
		return contract.Declaration{}, fmt.Errorf("an in-place workbench.pkl must amend the Repository.pkl contract, not %q", filename)
	}
	schema, version, err := schemaForSource(encoded, filename)
	if err != nil {
		return contract.Declaration{}, err
	}
	if !supportsRoles(version) {
		return contract.Declaration{}, fmt.Errorf("an in-place Workbench requires a 0.14.0 or 0.15.0 Repository declaration, got %s", version)
	}
	if version != subjectVersion {
		return contract.Declaration{}, fmt.Errorf("workbench.pkl is a %s Repository declaration but the InPlaceSubject is %s; remedy: amend the same contract version in both", version, subjectVersion)
	}
	evaluator, ok := toolchain.Evaluator.(versionedEvaluator)
	if !ok {
		return contract.Declaration{}, fmt.Errorf("an in-place Workbench requires an explicitly configured Pkl evaluator")
	}
	declaration, err := evaluator.EvaluateRepositoryDeclaration(ctx, encoded, schema)
	if err != nil {
		return contract.Declaration{}, fmt.Errorf("evaluate workbench.pkl: %w", err)
	}
	source := &discoverySource{ctx: ctx, evaluatorVersioned: evaluator, version: version}
	if err := source.mergeInRepositoryScopes(github, root, &declaration); err != nil {
		return contract.Declaration{}, err
	}
	for designation := range declaration.Includes {
		normalized, err := contract.NormalizeGitHubRepository(designation)
		if err != nil || normalized != github {
			return contract.Declaration{}, fmt.Errorf("an in-place Workbench refuses cross-repository includes; %q includes %q", github, designation)
		}
	}
	if len(declaration.Buildables) != 0 {
		return contract.Declaration{}, fmt.Errorf("an in-place Workbench projects no buildables; declare them in a context Workbench")
	}
	if declaration.Root == nil {
		return contract.Declaration{}, fmt.Errorf("an in-place Workbench owns the root package.json, so workbench.pkl must declare root { packageJson { fields { … } } }")
	}
	return declaration, nil
}

// layoutInput places every package, observes roles and projects, and gathers
// what the 0.14 projection reads.
func layoutInput(ctx context.Context, bun string, tree *layoutTree, root, version string, declaration contract.Declaration) (workspace.LayoutInput, []workspace.Note, error) {
	bases := declaration.TypeScript.Bases
	for _, name := range sortedKeysOf(bases) {
		if directory := bases[name].Directory; directory != "." {
			if _, err := realPathWithin(root, directory, directoryKind); err != nil {
				return workspace.LayoutInput{}, nil, fmt.Errorf("base %q directory %q: %w", name, directory, err)
			}
		}
	}
	packages := make([]workspace.LayoutPackage, 0, len(declaration.Packages))
	placed := map[string]string{}
	for _, name := range sortedKeysOf(declaration.Packages) {
		policy := declaration.Packages[name]
		if policy.Directory == "" {
			return workspace.LayoutInput{}, nil, fmt.Errorf("package %q has no directory; an in-place Repository places every package with directory or an in-repository scope", name)
		}
		if _, err := realPathWithin(root, policy.Directory, directoryKind); err != nil {
			return workspace.LayoutInput{}, nil, fmt.Errorf("locate package %q: %w", name, err)
		}
		if previous, exists := placed[policy.Directory]; exists {
			return workspace.LayoutInput{}, nil, fmt.Errorf("packages %q and %q both resolve to directory %q", previous, name, policy.Directory)
		}
		placed[policy.Directory] = name
		var derived *contract.DerivedExports
		if policy.DerivedExports != nil {
			if !supportsDerivedExports(version) {
				return workspace.LayoutInput{}, nil, fmt.Errorf("package %q derives its exports, which requires a 0.15.0 declaration, got %s", name, version)
			}
			exports, err := workspace.DeriveExports(name, policy.Directory, *policy.DerivedExports, tree.files)
			if err != nil {
				return workspace.LayoutInput{}, nil, err
			}
			derived = policy.DerivedExports
			policy.Exports, policy.DerivedExports = exports, nil
		}
		pkg := workspace.LayoutPackage{Name: name, Directory: policy.Directory, Policy: policy}
		if derived != nil {
			pkg.Derived, pkg.DerivedFiles = derived, workspace.PackageFiles(policy.Directory, tree.files)
		}
		roles := policy.EffectiveRoles()
		for _, roleName := range contract.SortedRoleNames(roles) {
			pkg.Roles = append(pkg.Roles, workspace.LayoutRole{Name: roleName, Role: roles[roleName], Config: path.Join(policy.Directory, "tsconfig."+roleName+".json")})
		}
		packages = append(packages, pkg)
	}
	for directory, name := range placed {
		for other, otherName := range placed {
			if other != directory && contract.PathWithin(other, directory) {
				return workspace.LayoutInput{}, nil, fmt.Errorf("package %q lies at %q, inside package %q at %q", otherName, other, name, directory)
			}
		}
	}
	projects := make([]workspace.LayoutRole, 0, len(declaration.TypeScript.Projects))
	for _, config := range sortedKeysOf(declaration.TypeScript.Projects) {
		if directory := path.Dir(config); directory != "." {
			if _, err := realPathWithin(root, directory, directoryKind); err != nil {
				return workspace.LayoutInput{}, nil, fmt.Errorf("project %q directory: %w", config, err)
			}
		}
		if _, owner := placed[path.Dir(config)]; owner && regexpRoleFile(path.Base(config)) {
			return workspace.LayoutInput{}, nil, fmt.Errorf("project %q is a role file of the package in %s; declare it as a role", config, path.Dir(config))
		}
		projects = append(projects, workspace.LayoutRole{Name: config, Role: declaration.TypeScript.Projects[config], Config: config})
	}
	notes, err := observeLayoutRoles(ctx, bun, tree, bases, packages, projects)
	if err != nil {
		return workspace.LayoutInput{}, nil, err
	}
	var circular []string
	circularSource := ""
	if declaration.CircularEdges != nil {
		circularSource = declaration.CircularEdges.Path
		circular, err = readCircularEdges(root, circularSource)
		if err != nil {
			return workspace.LayoutInput{}, nil, err
		}
	}
	manifests := []string{}
	for _, file := range tree.files {
		if path.Base(file) == "package.json" && path.Dir(file) != "." {
			manifests = append(manifests, path.Dir(file))
		}
	}
	return workspace.LayoutInput{
		Packages: packages, Projects: projects, Bases: bases,
		CircularEdges: circular, CircularSource: circularSource,
		Root: declaration.Root, GeneratedMarker: declaration.GeneratedMarker,
		RuntimeBuiltins:     workspace.RuntimeBuiltinModulesV0130(),
		Exists:              func(relative string) bool { _, err := realPathWithin(root, relative, regularFile); return err == nil },
		ManifestDirectories: manifests,
	}, notes, nil
}

func regexpRoleFile(name string) bool {
	return name == "tsconfig.json" || (strings.HasPrefix(name, "tsconfig.") && strings.HasSuffix(name, ".json") && name != "tsconfig.base.json")
}

// ownedFiles is the owned-file rule applied to tracked files: package.json,
// tsconfig.json and tsconfig.*.json in placed package directories; base
// files; .tsconfigs/** under index and package directories; standalone
// project files; the root package.json and tsconfig.json.
func ownedFiles(tracked []string, input workspace.LayoutInput, projection workspace.LayoutProjection) ([]string, error) {
	packageDirectories := map[string]bool{}
	for _, pkg := range input.Packages {
		packageDirectories[pkg.Directory] = true
	}
	indexRoots := []string{}
	for _, directory := range projection.IndexDirectories {
		indexRoots = append(indexRoots, joinRelative(cleanRelative(directory), ".tsconfigs/"))
	}
	for directory := range packageDirectories {
		indexRoots = append(indexRoots, directory+"/.tsconfigs/")
	}
	exact := map[string]bool{"package.json": true, "tsconfig.json": true}
	for _, base := range input.Bases {
		exact[workspace.BaseFile(base.Directory)] = true
	}
	for _, project := range input.Projects {
		exact[project.Config] = true
	}
	owned := []string{}
	foreign := []string{}
	for _, file := range tracked {
		directory, name := path.Dir(file), path.Base(file)
		switch {
		case exact[file]:
		case packageDirectories[directory] && (name == "package.json" || regexpRoleFile(name)):
		case hasAnyPrefix(file, indexRoots):
			// Only child indexes are owned below .tsconfigs; anything else
			// there is refused rather than deleted.
			if !indexDirectory(directory, indexRoots) || !strings.HasPrefix(name, "tsconfig.") || !strings.HasSuffix(name, ".json") {
				foreign = append(foreign, file)
				continue
			}
		default:
			continue
		}
		owned = append(owned, file)
	}
	if len(foreign) != 0 {
		return nil, fmt.Errorf("Workbench owns .tsconfigs directories for its child indexes, but they hold other tracked files: %s; remedy: move them out of .tsconfigs", strings.Join(foreign, ", "))
	}
	for file := range projection.Files {
		owned = append(owned, file)
	}
	sort.Strings(owned)
	return dedupeSorted(owned), nil
}

// indexDirectory reports whether directory is exactly one of the .tsconfigs
// roots (not a directory below one).
func indexDirectory(directory string, indexRoots []string) bool {
	for _, root := range indexRoots {
		if directory+"/" == root {
			return true
		}
	}
	return false
}

func hasAnyPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func dedupeSorted(values []string) []string {
	result := values[:0]
	for index, value := range values {
		if index > 0 && values[index-1] == value {
			continue
		}
		result = append(result, value)
	}
	return result
}

func (state *inPlaceState) compare() (CheckReport, error) {
	report := CheckReport{Repository: state.github, Owned: len(state.owned), Differing: []FileDifference{}, Missing: []string{}, Extra: []string{}, Notes: state.projection.Notes, Graph: state.projection.Graph}
	if report.Notes == nil {
		report.Notes = []workspace.Note{}
	}
	for _, relative := range state.owned {
		if err := requireNoSymlink(state.root, relative); err != nil {
			return CheckReport{}, err
		}
		want, projected := state.projection.Files[relative]
		current, err := os.ReadFile(filepath.Join(state.root, filepath.FromSlash(relative)))
		missing := errors.Is(err, os.ErrNotExist)
		if err != nil && !missing {
			return CheckReport{}, fmt.Errorf("read owned file %q: %w", relative, err)
		}
		switch {
		case !projected && !missing:
			report.Extra = append(report.Extra, relative)
		case projected && missing:
			report.Missing = append(report.Missing, relative)
		case projected && !bytes.Equal(current, want):
			report.Differing = append(report.Differing, FileDifference{Path: relative, Diff: unifiedDiff(relative, current, want)})
		}
	}
	return report, nil
}

// Human renders the report, showing at most limit diffs and saying how many
// it omitted. JSON output is never capped.
func (report CheckReport) Human(limit int) string {
	var output strings.Builder
	if report.Equal() {
		fmt.Fprintf(&output, "Workbench check: all %d owned files equal the projection.", report.Owned)
	} else {
		fmt.Fprintf(&output, "Workbench check: %d differing, %d missing, %d extra of %d owned files.", len(report.Differing), len(report.Missing), len(report.Extra), report.Owned)
	}
	for index, difference := range report.Differing {
		if index >= limit {
			fmt.Fprintf(&output, "\n… %d more differing files omitted (use --json for every diff)", len(report.Differing)-limit)
			break
		}
		output.WriteString("\n")
		output.WriteString(strings.TrimSuffix(difference.Diff, "\n"))
	}
	for _, missing := range report.Missing {
		fmt.Fprintf(&output, "\nmissing owned file: %s", missing)
	}
	for _, extra := range report.Extra {
		fmt.Fprintf(&output, "\nextra owned file: %s", extra)
	}
	if len(report.Notes) != 0 {
		counts := map[string]int{}
		for _, note := range report.Notes {
			counts[note.Kind]++
		}
		parts := []string{}
		for _, kind := range sortedKeysOf(counts) {
			parts = append(parts, fmt.Sprintf("%s %d", kind, counts[kind]))
		}
		fmt.Fprintf(&output, "\nInformational: %s (details in --json).", strings.Join(parts, ", "))
	}
	return output.String()
}

func sortedKeysOf[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// refuseInPlaceLayout refuses 0.14 layout fields in a context Workbench. A
// context Workbench projects a 0.14 declaration with the 0.13 workspace
// projection, so these fields would otherwise be silently ignored.
func refuseInPlaceLayout(github, version string, declaration contract.Declaration) error {
	if !supportsRoles(version) {
		return nil
	}
	fields := []string{}
	if !declaration.TypeScript.Empty() {
		fields = append(fields, "typescript")
	}
	if declaration.CircularEdges != nil {
		fields = append(fields, "circularEdges")
	}
	if declaration.Root != nil {
		fields = append(fields, "root")
	}
	if declaration.GeneratedMarker != nil {
		fields = append(fields, "generatedMarker")
	}
	for _, name := range sortedKeysOf(declaration.Packages) {
		policy := declaration.Packages[name]
		if len(policy.Roles) != 0 {
			fields = append(fields, "packages["+name+"].roles")
		}
		if len(policy.Fields.Members) != 0 {
			fields = append(fields, "packages["+name+"].fields")
		}
		if policy.DerivedExports != nil {
			fields = append(fields, "packages["+name+"].exports (DerivedExports)")
		}
		// The 0.13 projection always writes "private": true, so a 0.14
		// context declaration must say exactly that.
		if policy.Private == nil || !*policy.Private {
			fields = append(fields, "packages["+name+"].private")
		}
	}
	if len(fields) != 0 {
		return fmt.Errorf("repository %q declares %s, which only an in-place Workbench projects; remedy: declare an InPlaceSubject in the repository, or remove them", github, strings.Join(fields, ", "))
	}
	return nil
}
