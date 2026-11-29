package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phosphorco/workbench-go/internal/buildable"
	"github.com/phosphorco/workbench-go/internal/contract"
	"github.com/phosphorco/workbench-go/internal/evaluate"
	"github.com/phosphorco/workbench-go/internal/skills"
)

func TestCurrentBuildableSchemaCarriesOptionalObservedBindingInBothShapes(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	const candidateRepositoryURI = localV0120RepositoryURI
	const candidateScopeURI = localV0120PackageScopeURI
	repositorySchema, err := localRepositoryDeclarationSchema(candidateRepositoryURI)
	if err != nil {
		t.Fatal(err)
	}
	scopeSchema, err := evaluate.LocalContract(candidateScopeURI, localRepositoryContract)
	if err != nil {
		t.Fatal(err)
	}
	fixture := strings.Replace(buildablePklFixture, "inputDetection =", `buildInputBinding = "observed-v1"`+"\n    inputDetection =", 1)
	for _, test := range []struct {
		name, uri, prefix string
		schema            evaluate.Contract
		scope             bool
	}{
		{name: "repository", uri: candidateRepositoryURI, schema: repositorySchema},
		{name: "package scope", uri: candidateScopeURI, prefix: `scope = "@fixture"`, schema: scopeSchema, scope: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := []byte(fmt.Sprintf("amends %q\n%s\n%s", test.uri, test.prefix, fixture))
			var declaration contract.Declaration
			var err error
			if test.scope {
				declaration, err = evaluator.EvaluatePackageScopeDeclarationV030(t.Context(), source, test.schema)
			} else {
				declaration, err = evaluator.EvaluateRepositoryDeclaration(t.Context(), source, test.schema)
			}
			if err != nil {
				t.Fatal(err)
			}
			binding := declaration.Buildables["hello"].BuildInputBinding
			if binding == nil || *binding != "observed-v1" {
				t.Fatalf("binding = %v", binding)
			}
			routed, err := EvaluateCurrentDeclaration(t.Context(), evaluator, source)
			if err != nil {
				t.Fatal(err)
			}
			if got := routed.Buildables["hello"].BuildInputBinding; got == nil || *got != "observed-v1" {
				t.Fatalf("routed binding = %v", got)
			}
			projection, err := buildable.EncodeProjection([]buildable.ProjectionOwner{{Identity: "example/fixture", RepositoryPath: "repos/fixture", Source: source, Buildables: declaration.Buildables}})
			if err != nil {
				t.Fatal(err)
			}
			var decoded buildable.Projection
			if err := json.Unmarshal(projection, &decoded); err != nil {
				t.Fatal(err)
			}
			projected := decoded.Buildables["hello"].Declaration.BuildInputBinding
			if projected == nil || *projected != "observed-v1" {
				t.Fatalf("projected binding = %v", projected)
			}
		})
	}
}

func TestHistorical0140SchemaBytesMatchPublishedPackage(t *testing.T) {
	// Digests of pkl/*.pkl inside the published workbench@0.14.0.zip.
	for name, test := range map[string]struct{ value, digest string }{
		"Repository":             {historicalRepository0140, "882e39404bb2ec53c9dab9d939969b95afd6d416f4055929faf11a622f94d646"},
		"PackageScopeRepository": {historicalPackageScope0140, "05563164633c6961a9c79d40f32864f4076b6dcc46a1c7fa0eae8921f871ef0f"},
	} {
		got := sha256.Sum256([]byte(test.value))
		if hex.EncodeToString(got[:]) != test.digest {
			t.Errorf("published 0.14.0 %s schema bytes changed", name)
		}
	}
	// The WorkbenchSubject and InPlaceSubject contracts are unchanged since
	// 0.14.0, so both versions select the current bytes.
	subject := sha256.Sum256([]byte(localSubjectContract))
	if hex.EncodeToString(subject[:]) != "e119dc2246b2ff4091255848a6fd997fb6b19b99be623154293a68c56922b101" {
		t.Error("the WorkbenchSubject contract changed; freeze the published 0.14.0 bytes before changing it")
	}
	got := sha256.Sum256([]byte(localInPlaceSubjectContract))
	if hex.EncodeToString(got[:]) != "c26b01fac9733a1671b7d441a71fef13d82ef36e02cf2a5325f1a131774b4245" {
		t.Error("the InPlaceSubject contract changed; freeze the published 0.14.0 bytes before changing it")
	}
}

func TestHistorical0130SchemaBytesMatchPublishedPackage(t *testing.T) {
	// Digests of pkl/*.pkl inside the published workbench@0.13.0.zip.
	for name, test := range map[string]struct{ value, digest string }{
		"Repository":             {historicalRepository0130, "c4f0488f6b804c64bf15b879efbfe136bcd78e9d4560635f53aed7cc932e75dc"},
		"PackageScopeRepository": {historicalPackageScope0130, "60b0bcf3e52da4d6be01580bee6cf3d95eef7a810daa3a767be08d0c00de763d"},
	} {
		got := sha256.Sum256([]byte(test.value))
		if hex.EncodeToString(got[:]) != test.digest {
			t.Errorf("published 0.13.0 %s schema bytes changed", name)
		}
	}
}

func TestHistorical0120SchemaBytesMatchPublishedPackage(t *testing.T) {
	// Digests of pkl/*.pkl inside the published workbench@0.12.0.zip.
	for name, test := range map[string]struct{ value, digest string }{
		"Repository":             {historicalRepository0120, "b908a59f0d93b08f3cac3342ae76436e1af7a8855af611ed983ce5b5995efad7"},
		"PackageScopeRepository": {historicalPackageScope0120, "a5a856d5c3d5e4fd0586d5009d512d9c2a7eb688a2383cce480c20fd27bdf077"},
	} {
		got := sha256.Sum256([]byte(test.value))
		if hex.EncodeToString(got[:]) != test.digest {
			t.Errorf("published 0.12.0 %s schema bytes changed", name)
		}
	}
}

func TestHistorical090SchemaBytesMatchPublishedPackage(t *testing.T) {
	for name, test := range map[string]struct{ value, digest string }{
		"Repository":             {historicalRepository090, "a9cf70ad4032b260fa847f6cd0aabbae358b1f1fe16f793bef9f046afbc479ae"},
		"PackageScopeRepository": {historicalPackageScope090, "48f942e070d5da70273c6f8ace3ab4a41223a88fa9b2f3d6fd7c97dcf930d2d2"},
		"Verifier":               {historicalVerifier090, "56991364957d7275ff4ff485c666eb844b56ea1e26e11951b97cdaebbbcd7b8d"},
		"Focus":                  {historicalFocus090, "aabc2682f29705eaa205a0173f4350123b3015cbfabbe1b4afb9d6212bcceff7"},
	} {
		got := sha256.Sum256([]byte(test.value))
		if hex.EncodeToString(got[:]) != test.digest {
			t.Errorf("published %s schema bytes changed", name)
		}
	}
}

func TestHistoricalLocalBuildableSchemasDoNotAcquireObservedBinding(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	bound := strings.Replace(buildablePklFixture, "inputDetection =", `buildInputBinding = "observed-v1"`+"\n    inputDetection =", 1)
	for _, test := range []struct{ uri, prefix string }{
		{localV060RepositoryURI, ""}, {localV061RepositoryURI, ""},
		{localV060PackageScopeURI, `scope = "@fixture"`}, {localV061PackageScopeURI, `scope = "@fixture"`},
	} {
		t.Run(test.uri, func(t *testing.T) {
			legacy := []byte(fmt.Sprintf("amends %q\n%s\n%s", test.uri, test.prefix, buildablePklFixture))
			declaration, err := EvaluateCurrentDeclaration(t.Context(), evaluator, legacy)
			if err != nil {
				t.Fatal(err)
			}
			if declaration.Buildables["hello"].BuildInputBinding != nil {
				t.Fatal("historical declaration gained binding")
			}
			source := []byte(fmt.Sprintf("amends %q\n%s\n%s", test.uri, test.prefix, bound))
			if _, err := EvaluateCurrentDeclaration(t.Context(), evaluator, source); err == nil {
				t.Fatal("historical schema accepted observed binding")
			}
		})
	}
}

func TestGeneratedLocalContractsMatchPublishedSourceCandidates(t *testing.T) {
	for path, generated := range map[string]string{
		"../../pkl/WorkbenchSubject.pkl":       localSubjectContract,
		"../../pkl/PackageScopeRepository.pkl": localRepositoryContract,
		"../../pkl/Repository.pkl":             localRepositoryDeclarationContract,
		"../../pkl/Verifier.pkl":               localVerifierContract,
		"../../pkl/Focus.pkl":                  localFocusContract,
	} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(contents) != generated {
			t.Fatalf("generated contract is stale for %s", path)
		}
	}
}

func TestHistoricalContractSelectionRemainsSupported(t *testing.T) {
	for _, historical := range []string{"0.7.0", "0.8.0", "0.9.0", "0.10.0", "0.11.0", "0.12.0", "0.13.0", "0.14.0"} {
		t.Run(historical, func(t *testing.T) {
			source := []byte(fmt.Sprintf(`amends "package://github.com/phosphorco/workbench-go/releases/download/%s/workbench@%s#/Repository.pkl"`, historical, historical))
			if _, version, err := schemaForSource(source, "Repository.pkl"); err != nil {
				t.Fatalf("%s contract selection: %v", historical, err)
			} else if version != historical {
				t.Fatalf("contract version = %q, want %s", version, historical)
			}
			if !isVersionedContract(historical) {
				t.Fatalf("%s contract lost versioned setup semantics", historical)
			}
		})
	}
}

// The buildable projection digest names the 0.12.0 repository schemas, whose
// buildable classes 0.13.0 carries unchanged. 0.13.0 changed only package
// layout, which the buildable projection does not record, so the projection
// keeps its released digest rather than invalidating every existing projection.
func TestBuildableProjectionSchemaDigestMatchesItsBuildableSchema(t *testing.T) {
	schemas := historicalPackageScope0120 + historicalRepository0120
	digest := sha256.Sum256([]byte(schemas))
	if got := hex.EncodeToString(digest[:]); got != buildable.ProjectionSchemaDigest {
		t.Fatalf("buildable projection schema digest = %s, want %s", buildable.ProjectionSchemaDigest, got)
	}
	for name, pair := range map[string][2]string{
		"PackageScopeRepository": {historicalPackageScope0120, localRepositoryContract},
		"Repository":             {historicalRepository0120, localRepositoryDeclarationContract},
	} {
		if frozen, current := buildableSchemaSection(t, pair[0]), buildableSchemaSection(t, pair[1]); frozen != current {
			t.Fatalf("current %s buildable schema differs from 0.12.0; a buildable schema edit must update buildable.ProjectionSchemaDigest", name)
		}
	}
}

func buildableSchemaSection(t *testing.T, schema string) string {
	t.Helper()
	// The buildable classes and the typealiases they or the buildables mapping
	// name. Each alias runs to the next top-level declaration.
	aliases := ""
	for _, name := range []string{"NonEmptyString", "PackageName", "BuildableName", "RelativePath"} {
		start := strings.Index(schema, "typealias "+name+" =")
		if start < 0 {
			t.Fatalf("schema lacks typealias %s", name)
		}
		end := start + 1
		for end < len(schema) {
			next := strings.IndexByte(schema[end:], '\n')
			if next < 0 {
				end = len(schema)
				break
			}
			end += next + 1
			if end >= len(schema) || (schema[end] != ' ' && schema[end] != ')' && schema[end] != '\t') {
				break
			}
		}
		aliases += schema[start:end]
	}
	if !strings.Contains(schema, "buildables: Mapping<BuildableName, Buildable> = new {}") {
		t.Fatal("schema lacks the buildables mapping")
	}
	start := strings.Index(schema, "class GitHeadTreeInputDetection {")
	end := strings.Index(schema, "/// Repository identity is derived")
	if end < 0 {
		end = strings.Index(schema, "scope: PackageScope")
	}
	if start < 0 || end < start {
		t.Fatal("buildable schema section is not delimited")
	}
	return aliases + schema[start:end]
}

func TestHistoricalRepositorySchemasRemainBuildableFree(t *testing.T) {
	for name, schema := range map[string]string{
		"PackageScopeRepository": localV050RepositoryContract,
		"Repository":             localV050RepositoryDeclarationContract,
	} {
		if strings.Contains(schema, "buildables:") || strings.Contains(schema, "class Buildable") {
			t.Fatalf("immutable 0.5 %s schema gained buildable semantics", name)
		}
	}
	if !strings.Contains(localRepositoryContract, "buildables:") || !strings.Contains(localRepositoryDeclarationContract, "buildables:") {
		t.Fatal("0.6 candidate schemas omit buildables")
	}
}

func TestEvaluateCurrentDeclarationLoadsBuildablesForBothResourceShapes(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	pkl, err = filepath.Abs(pkl)
	if err != nil {
		t.Fatal(err)
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, uri, prefix string
	}{
		{name: "package scope", uri: localV060PackageScopeURI, prefix: `scope = "@fixture"`},
		{name: "repository", uri: localV060RepositoryURI},
		{name: "historical 0.6.1 package scope", uri: localV061PackageScopeURI, prefix: `scope = "@fixture"`},
		{name: "historical 0.6.1 repository", uri: localV061RepositoryURI},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := []byte(fmt.Sprintf("amends %q\n%s\n%s", test.uri, test.prefix, buildablePklFixture))
			declaration, err := EvaluateCurrentDeclaration(context.Background(), evaluator, source)
			if err != nil {
				t.Fatal(err)
			}
			candidate, exists := declaration.Buildables["hello"]
			if !exists || candidate.Candidates[0].InputStrategy != "gitWorktree" || candidate.Candidates[1].InputStrategy != "gitHeadTree" {
				t.Fatalf("evaluated buildable = %#v", candidate)
			}
		})
	}
	oldSource := []byte(fmt.Sprintf("amends %q\n", localV050RepositoryURI))
	if _, err := EvaluateCurrentDeclaration(context.Background(), evaluator, oldSource); err == nil || !strings.Contains(err.Error(), "requires a 0.6.0, 0.6.1, 0.7.0, 0.8.0, 0.9.0, 0.10.0, 0.11.0, 0.12.0, 0.13.0, 0.14.0, or 0.15.0") {
		t.Fatalf("0.5 lifecycle declaration error = %v", err)
	}
}

func TestEvaluateCurrentDeclarationLoadsAPlatformOutputSetAndKeepsLegacyPathParseable(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	source := []byte(fmt.Sprintf(`amends %q

buildables {
  ["browser-module"] = new Buildable {
    inputDetection = new GitHeadTreeInputDetection { paths { "producer.txt" } }
    buildCommand = new BuildCommand { executable = "true" }
    manifest = new ManifestContract { schemaVersion = 1; kind = "browser-module"; contractId = "browser-module-v1" }
    candidates {
      new BuildableCandidate { root = ".local-build/browser-module"; inputStrategy = "gitWorktree"; invalidRemedy = "Rebuild it." }
      new BuildableCandidate { root = ".ci-build/browser-module"; inputStrategy = "gitHeadTree"; invalidRemedy = "Restore it." }
    }
    platforms {
      ["browser-wasm"] = new BuildablePlatformOutput {
        os { "browser" }
        arch { "wasm32" }
        outputs {
          new BuildableOutput { path = "browser.js"; destination = "dist/browser.js"; kind = "module" }
          new BuildableOutput { path = "browser.wasm"; destination = "dist/browser.wasm"; kind = "wasm" }
        }
      }
    }
  }
}
`, localV060RepositoryURI))
	declaration, err := EvaluateCurrentDeclaration(context.Background(), evaluator, source)
	if err != nil {
		t.Fatal(err)
	}
	platform := declaration.Buildables["browser-module"].Platforms["browser-wasm"]
	if len(platform.Outputs) != 2 || platform.Outputs[0].Destination != "dist/browser.js" || platform.Outputs[1].Kind != "wasm" {
		t.Fatalf("evaluated output set = %#v", platform.Outputs)
	}
}

func TestEvaluateCurrentDeclarationCarriesTypedPackageMetadata(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	source := []byte(fmt.Sprintf(`amends %q
packages {
  ["@fixture/app"] {
    dependencies { ["alchemy"] = "2.0.0-beta.52" }
    devDependencies { ["@phosphor/test"] = "workspace:*" }
    imports { ["#src/*"] = "./src/*" }
    exports { ["./Feature"] = "./src/Feature.ts" }
  }
}
`, localV060RepositoryURI))
	declaration, err := EvaluateCurrentDeclaration(context.Background(), evaluator, source)
	if err != nil {
		t.Fatal(err)
	}
	policy := declaration.Packages["@fixture/app"]
	if policy.Dependencies["alchemy"] != "2.0.0-beta.52" || policy.DevDependencies["@phosphor/test"] != "workspace:*" || policy.Imports["#src/*"] != "./src/*" || policy.Exports["./Feature"] != "./src/Feature.ts" {
		t.Fatalf("evaluated package metadata = %#v", policy)
	}
}

const buildablePklFixture = `
buildables {
  ["hello"] = new Buildable {
    inputDetection = new GitHeadTreeInputDetection { paths { "producer.txt" } }
    buildCommand = new BuildCommand { executable = "mise"; arguments { "run"; "hello:build-local" } }
    manifest = new ManifestContract {
      schemaVersion = 2
      kind = "hello-artifact-manifest"
      contractId = "hello-v2"
      expectedSource { ["repository"] = "https://example.test/hello" }
      requiredSourceFields { "revision" }
    }
    candidates {
      new BuildableCandidate {
        root = ".local-build/hello"
        inputStrategy = "gitWorktree"
        invalidRemedy = "Rebuild the local candidate."
      }
      new BuildableCandidate {
        root = ".ci-build/hello"
        inputStrategy = "gitHeadTree"
        invalidRemedy = "Restore the committed candidate."
      }
    }
    platforms {
      ["linux-x86_64"] = new BuildablePlatformOutput {
        os { "linux" }
        arch { "amd64" }
        path = "bin/hello"
      }
    }
  }
}
`

func TestSchemaForSourceDiscriminatesReleasedAndCurrentPackageScopeContracts(t *testing.T) {
	for _, test := range []struct {
		uri     string
		version string
	}{
		{uri: localV020PackageScopeURI, version: "0.2.0"},
		{uri: localV030PackageScopeURI, version: "0.3.0"},
		{uri: localV040PackageScopeURI, version: "0.4.0"},
		{uri: localV050PackageScopeURI, version: "0.5.0"},
		{uri: localV060PackageScopeURI, version: "0.6.0"},
		{uri: localV061PackageScopeURI, version: "0.6.1"},
	} {
		source := []byte(fmt.Sprintf("amends %q\n", test.uri))
		if _, version, err := schemaForSource(source, "PackageScopeRepository.pkl"); err != nil {
			t.Fatalf("%s schema: %v", test.version, err)
		} else if version != test.version {
			t.Fatalf("%s URI selected %q", test.version, version)
		}
	}
	if _, version, err := schemaForSource([]byte(`amends "package://github.com/phosphorco/workbench-go/releases/download/0.3.0/workbench@0.3.0#/PackageScopeRepository.pkl"`), "PackageScopeRepository.pkl"); err != nil {
		t.Fatal(err)
	} else if version != "0.3.0" {
		t.Fatalf("released 0.3 package selected %q", version)
	}
	if _, version, err := schemaForSource([]byte(`amends "package://github.com/phosphorco/workbench-go/releases/download/0.4.0/workbench@0.4.0#/PackageScopeRepository.pkl"`), "PackageScopeRepository.pkl"); err != nil {
		t.Fatal(err)
	} else if version != "0.4.0" {
		t.Fatalf("released 0.4 package selected %q", version)
	}
	if _, version, err := schemaForSource([]byte(`amends "package://github.com/phosphorco/workbench-go/releases/download/0.5.0/workbench@0.5.0#/PackageScopeRepository.pkl"`), "PackageScopeRepository.pkl"); err != nil {
		t.Fatal(err)
	} else if version != "0.5.0" {
		t.Fatalf("released 0.5 package selected %q", version)
	}
	if _, version, err := schemaForSource([]byte(`amends "package://github.com/phosphorco/workbench-go/releases/download/0.6.2/workbench@0.6.1#/PackageScopeRepository.pkl"`), "PackageScopeRepository.pkl"); err != nil {
		t.Fatal(err)
	} else if version != "0.6.1" {
		t.Fatalf("independent release coordinate selected %q", version)
	}
	if _, _, err := schemaForSource([]byte(`amends "package://example.invalid/releases/download/0.4.0/workbench@0.4.0#/PackageScopeRepository.pkl"`), "PackageScopeRepository.pkl"); err == nil {
		t.Fatal("foreign package URI was accepted by release-shaped substring")
	}
	if _, version, err := schemaForSource([]byte(`amends "workbench-contract:/0.5.0/WorkbenchSubject.pkl"`), "WorkbenchSubject.pkl"); err != nil {
		t.Fatal(err)
	} else if version != "0.5.0" {
		t.Fatalf("local current Subject selected %q", version)
	}
}

func TestObservePackagesV030AndLaterUseOneNestedLawForSingletonAndMultiplePackages(t *testing.T) {
	root := t.TempDir()
	resourceRoot := filepath.Join(root, "pkg", "@workbench-entry")
	write(t, filepath.Join(resourceRoot, "app", "src", "index.ts"), "export const app = true\n")
	write(t, filepath.Join(resourceRoot, "tool", "src", "index.ts"), "export const tool = true\n")

	for _, version := range []string{"0.3.0", "0.4.0", "0.5.0", "0.6.0", "0.6.1"} {
		resource := Resource{
			Identity:      "@workbench-entry",
			CanonicalPath: "pkg/@workbench-entry",
			Shape:         contract.ResourceShape{Kind: contract.PackageScopeShape, Scope: "@workbench-entry"},
			Packages:      map[string]contract.PackagePolicy{"@workbench-entry/app": {}},
		}
		singleton, err := observePackages(root, []Resource{resource}, version)
		if err != nil {
			t.Fatal(err)
		}
		if len(singleton) != 1 || filepath.ToSlash(singleton[0].Directory) != "pkg/@workbench-entry/app" {
			t.Fatalf("%s singleton packages = %#v", version, singleton)
		}

		resource.Packages["@workbench-entry/tool"] = contract.PackagePolicy{}
		multiple, err := observePackages(root, []Resource{resource}, version)
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[string]string, len(multiple))
		for _, pkg := range multiple {
			got[pkg.Name] = filepath.ToSlash(pkg.Directory)
		}
		want := map[string]string{
			"@workbench-entry/app":  "pkg/@workbench-entry/app",
			"@workbench-entry/tool": "pkg/@workbench-entry/tool",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s multiple package directories = %#v, want %#v", version, got, want)
		}
		if got["@workbench-entry/app"] != filepath.ToSlash(singleton[0].Directory) {
			t.Fatalf("%s adding a package relocated app from %q to %q", version, singleton[0].Directory, got["@workbench-entry/app"])
		}
	}
}

func TestObservePackagesRoutesPackageScopePlacementByExactContractVersion(t *testing.T) {
	root := t.TempDir()
	resourceRoot := filepath.Join(root, "pkg", "@workbench-entry")
	write(t, filepath.Join(resourceRoot, "src", "index.ts"), "export const historical = true\n")
	resource := Resource{
		Identity:      "@workbench-entry",
		CanonicalPath: "pkg/@workbench-entry",
		Shape:         contract.ResourceShape{Kind: contract.PackageScopeShape, Scope: "@workbench-entry"},
		Packages:      map[string]contract.PackagePolicy{"@workbench-entry/app": {}},
	}
	for _, version := range []string{"0.1.0", "0.2.0"} {
		packages, err := observePackages(root, []Resource{resource}, version)
		if err != nil {
			t.Fatalf("%s historical placement: %v", version, err)
		}
		if got := filepath.ToSlash(packages[0].Directory); got != "pkg/@workbench-entry" {
			t.Fatalf("%s package directory = %q, want historical resource root", version, got)
		}
	}
	if _, err := observePackages(root, []Resource{resource}, "0.3.0"); err == nil || !strings.Contains(err.Error(), `has non-canonical source layout(s) ["src"]; requires "app/src"`) {
		t.Fatalf("0.3.0 root-layout refusal = %v", err)
	}
}

func TestObservePackagesV030RetainsDistinctRepositoryPlacement(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "repos", "workbench-fixture-library", "src", "index.ts"), "export const library = true\n")
	resource := Resource{
		Identity:      "phosphorco/workbench-fixture-library",
		CanonicalPath: "repos/workbench-fixture-library",
		Shape:         contract.ResourceShape{Kind: contract.RepositoryShape},
		Packages:      map[string]contract.PackagePolicy{"@workbench-library/shared": {}},
	}
	packages, err := observePackages(root, []Resource{resource}, "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.ToSlash(packages[0].Directory); got != "repos/workbench-fixture-library" {
		t.Fatalf("Repository package directory = %q", got)
	}
}

func TestObservePackagesV030RefusesNonCanonicalLayoutsWithoutGeneratedMutation(t *testing.T) {
	tests := []struct {
		name       string
		sourceDirs []string
		want       string
	}{
		{name: "missing", want: `PackageScope package "@workbench-entry/app" requires canonical source directory "app/src"`},
		{name: "root", sourceDirs: []string{"src"}, want: `PackageScope package "@workbench-entry/app" has non-canonical source layout(s) ["src"]; requires "app/src"`},
		{name: "guessed packages directory", sourceDirs: []string{"packages/app/src"}, want: `PackageScope package "@workbench-entry/app" has non-canonical source layout(s) ["packages/app/src"]; requires "app/src"`},
		{name: "ambiguous", sourceDirs: []string{"app/src", "src", "packages/app/src"}, want: `PackageScope package "@workbench-entry/app" has non-canonical source layout(s) ["src" "packages/app/src"]; requires "app/src"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			resourceRoot := filepath.Join(root, "pkg", "@workbench-entry")
			if err := os.MkdirAll(resourceRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, sourceDir := range test.sourceDirs {
				write(t, filepath.Join(resourceRoot, filepath.FromSlash(sourceDir), "index.ts"), "export const source = true\n")
			}
			write(t, filepath.Join(root, "package.json"), "preserve root manifest\n")
			write(t, filepath.Join(resourceRoot, "package.json"), "preserve resource manifest\n")
			beforeRoot := mustRead(t, filepath.Join(root, "package.json"))
			beforeResource := mustRead(t, filepath.Join(resourceRoot, "package.json"))
			resource := Resource{
				Identity:      "@workbench-entry",
				CanonicalPath: "pkg/@workbench-entry",
				Shape:         contract.ResourceShape{Kind: contract.PackageScopeShape, Scope: "@workbench-entry"},
				Packages:      map[string]contract.PackagePolicy{"@workbench-entry/app": {}},
			}
			_, err := observePackages(root, []Resource{resource}, "0.3.0")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
			if after := mustRead(t, filepath.Join(root, "package.json")); !slices.Equal(after, beforeRoot) {
				t.Fatal("refusal changed root generated output")
			}
			if after := mustRead(t, filepath.Join(resourceRoot, "package.json")); !slices.Equal(after, beforeResource) {
				t.Fatal("refusal changed resource generated output")
			}
		})
	}
}

func TestRunWithV030RefusesRootPackageLayoutBeforeGeneratedMutation(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "workbench-fixture-entry", fmt.Sprintf("amends %q\n\nscope = \"@workbench-entry\"\npackages { [\"@workbench-entry/app\"] {} }\n", localV030PackageScopeURI), map[string]string{
		"src/index.ts": "export const rootShortcut = true\n",
	})
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/v030-invalid\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/workbench-fixture-entry\" }\n", localV030SubjectURI))
	write(t, filepath.Join(workbench, "package.json"), "preserve root projection\n")
	before := mustRead(t, filepath.Join(workbench, "package.json"))

	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	_, err = RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err == nil || !strings.Contains(err.Error(), `has non-canonical source layout(s) ["src"]; requires "app/src"`) {
		t.Fatalf("root shortcut refusal = %v", err)
	}
	if after := mustRead(t, filepath.Join(workbench, "package.json")); !slices.Equal(after, before) {
		t.Fatal("invalid PackageScope topology changed root generated projection")
	}
	for _, path := range []string{
		"pkg/@workbench-entry/app/package.json",
		"pkg/@workbench-entry/app/tsconfig.json",
		"tsconfig.json",
	} {
		if _, err := os.Stat(filepath.Join(workbench, filepath.FromSlash(path))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid PackageScope topology created %s: %v", path, err)
		}
	}
}

func TestRunWithV060ReportsClosureGapBeforeCanonicalOrGeneratedMutation(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "services", fmt.Sprintf("amends %q\n\nscope = \"@services\"\npackages { [\"@services/app\"] {} }\n", localV060PackageScopeURI), map[string]string{
		".gitignore":       "app/package.json\napp/tsconfig.json\napp/dist/\n.agents/skills/\n",
		"app/src/index.ts": "// import { falsePositive } from \"@comment/not-a-package\"\n/** prose from \"@docs/not-a-package\" */\nconst prose = \"from '@string/not-a-package'\"\nimport { Paths } from \"@application-hosts/local-dev-server/Paths\"\nexport { Paths }\n",
	})
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")

	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/closure-gap\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/services\" }\n", localV060SubjectURI))
	write(t, filepath.Join(workbench, "package.json"), "preserve generated sentinel\n")
	before := mustRead(t, filepath.Join(workbench, "package.json"))

	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	_, err = RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err == nil {
		t.Fatal("missing closure package was accepted")
	}
	for _, fact := range []string{
		"workspace closure contains 1 gap(s)",
		"pkg/@services/app/src/index.ts:4",
		"@services/app",
		"@application-hosts/local-dev-server/Paths",
		"add the Repository",
		"to includes",
		"external dependency class",
	} {
		if !strings.Contains(err.Error(), fact) {
			t.Fatalf("closure diagnostic lacks %q:\n%v", fact, err)
		}
	}
	if after := mustRead(t, filepath.Join(workbench, "package.json")); !slices.Equal(after, before) {
		t.Fatal("closure refusal changed generated package projection")
	}
	for _, path := range []string{"pkg/@services", ".workbench/buildables.json", "tsconfig.json"} {
		if _, statErr := os.Stat(filepath.Join(workbench, filepath.FromSlash(path))); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("closure refusal created %s: %v", path, statErr)
		}
	}
}

func TestRunWithV030ReturnsEvaluatedContractVersion(t *testing.T) {
	root := t.TempDir()
	temporary := filepath.Join(root, "tmp")
	if err := os.MkdirAll(temporary, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temporary)
	t.Setenv("BUN_INSTALL_CACHE_DIR", filepath.Join(root, "bun-cache"))
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "workbench-fixture-entry", fmt.Sprintf("amends %q\n\nscope = \"@workbench-entry\"\npackages { [\"@workbench-entry/app\"] {} }\n", localV030PackageScopeURI), map[string]string{
		".gitignore":       "app/package.json\napp/tsconfig.json\napp/dist/\n.agents/skills/\n",
		"app/src/index.ts": "export const nested = true\n",
	})
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/v030\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/workbench-fixture-entry\" }\n", localV030SubjectURI))
	write(t, filepath.Join(workbench, "AGENTS.pkl"), fmt.Sprintf("amends %q\n\nprose = \"Version witness.\"\n", localV030AgentInstructionsURI))
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err != nil {
		t.Fatal(err)
	}
	if result.ContractVersion != "0.3.0" {
		t.Fatalf("contract version = %q, want 0.3.0", result.ContractVersion)
	}
	if _, err := os.Stat(filepath.Join(workbench, "pkg", "@workbench-entry", "app", "tsconfig.json")); err != nil {
		t.Fatalf("nested package projection: %v", err)
	}
}

func TestObservePackagesV030RefusesSymlinkedCanonicalDirectoriesWithoutOutsideMutation(t *testing.T) {
	tests := []struct {
		name string
		link func(t *testing.T, resourceRoot, outside string)
		want string
	}{
		{
			name: "package leaf",
			link: func(t *testing.T, resourceRoot, outside string) {
				t.Helper()
				if err := os.Symlink(outside, filepath.Join(resourceRoot, "app")); err != nil {
					t.Fatal(err)
				}
			},
			want: `canonical package directory "app" must be a real directory, not a symlink`,
		},
		{
			name: "source directory",
			link: func(t *testing.T, resourceRoot, outside string) {
				t.Helper()
				if err := os.Mkdir(filepath.Join(resourceRoot, "app"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "src"), filepath.Join(resourceRoot, "app", "src")); err != nil {
					t.Fatal(err)
				}
			},
			want: `canonical source directory "app/src" must be a real directory, not a symlink`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			resourceRoot := filepath.Join(root, "pkg", "@workbench-entry")
			if err := os.MkdirAll(resourceRoot, 0o755); err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			write(t, filepath.Join(outside, "src", "index.ts"), "export const outside = true\n")
			write(t, filepath.Join(outside, "sentinel.txt"), "outside must remain byte-identical\n")
			test.link(t, resourceRoot, outside)
			beforeOutside := readTree(t, outside)
			resource := Resource{
				Identity:      "@workbench-entry",
				CanonicalPath: "pkg/@workbench-entry",
				Shape:         contract.ResourceShape{Kind: contract.PackageScopeShape, Scope: "@workbench-entry"},
				Packages:      map[string]contract.PackagePolicy{"@workbench-entry/app": {}},
			}
			_, err := observePackages(root, []Resource{resource}, "0.3.0")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("symlink refusal = %v, want %q", err, test.want)
			}
			if afterOutside := readTree(t, outside); !reflect.DeepEqual(afterOutside, beforeOutside) {
				t.Fatalf("symlink refusal mutated outside tree:\nbefore=%#v\nafter=%#v", beforeOutside, afterOutside)
			}
			for _, generated := range []string{"package.json", "tsconfig.json"} {
				if _, err := os.Stat(filepath.Join(outside, generated)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("symlink refusal created outside %s: %v", generated, err)
				}
			}
		})
	}
}

func TestRunAssemblesClosureConvergesAndPreservesSource(t *testing.T) {
	fixture := newSetupFixture(t)
	first, err := Run(context.Background(), fixture.workbench)
	if err != nil {
		t.Fatal(err)
	}
	if first.ContractVersion != "0.1.0" {
		t.Fatalf("contract version = %q, want 0.1.0", first.ContractVersion)
	}
	if len(first.Resources) != 2 {
		t.Fatalf("resources = %#v", first.Resources)
	}
	for _, path := range []string{"pkg/@basindb", "pkg/@phosphorco"} {
		if branch := git(t, filepath.Join(fixture.workbench, filepath.FromSlash(path)), "branch", "--show-current"); branch != "local/meaningful-slice" {
			t.Fatalf("%s branch = %q", path, branch)
		}
	}
	sourcePath := filepath.Join(fixture.workbench, "pkg/@basindb/source-owned.txt")
	if err := os.WriteFile(sourcePath, []byte("preserve me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := git(t, filepath.Join(fixture.workbench, "pkg/@basindb"), "status", "--porcelain=v1", "--untracked-files=all")
	second, err := Run(context.Background(), fixture.workbench)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.ChangedPaths) != 0 {
		t.Fatalf("second setup changed %#v", second.ChangedPaths)
	}
	after := git(t, filepath.Join(fixture.workbench, "pkg/@basindb"), "status", "--porcelain=v1", "--untracked-files=all")
	if before != after || !strings.Contains(after, "source-owned.txt") {
		t.Fatalf("source status changed: before %q after %q", before, after)
	}
}

func TestRunRefusesDirtyOtherBranchWithoutCanonicalGitMutation(t *testing.T) {
	fixture := newSetupFixture(t)
	if _, err := Run(context.Background(), fixture.workbench); err != nil {
		t.Fatal(err)
	}
	basindb := filepath.Join(fixture.workbench, "pkg/@basindb")
	git(t, basindb, "checkout", "main")
	if err := os.WriteFile(filepath.Join(basindb, "dirty.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitSnapshot(t, basindb)
	if _, err := Run(context.Background(), fixture.workbench); err == nil || !strings.Contains(err.Error(), "dirty checkout") {
		t.Fatalf("unsafe setup error = %v", err)
	}
	after := gitSnapshot(t, basindb)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("canonical Git state mutated:\nbefore=%#v\nafter=%#v", before, after)
	}
}

func TestReadManagedCheckoutsRejectsTamperedDeletionProvenance(t *testing.T) {
	tests := map[string]string{
		"trailing JSON":            `{"version":1,"resources":[]} {}`,
		"shape identity mismatch":  `{"version":1,"resources":[{"identity":"someone/else","github":"phosphorco/workbench-fixture-entry","shape":{"kind":"repository"},"canonicalPath":"repos/workbench-fixture-entry","createdByWorkbench":true}]}`,
		"duplicate canonical path": `{"version":1,"resources":[{"identity":"phosphorco/one","github":"phosphorco/one","shape":{"kind":"repository"},"canonicalPath":"repos/one","createdByWorkbench":true},{"identity":"another/one","github":"another/one","shape":{"kind":"repository"},"canonicalPath":"repos/one","createdByWorkbench":true}]}`,
	}
	for name, encoded := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, ".workbench"), 0o700); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, ".workbench", "managed-checkouts.json"), encoded)
			if _, err := ReadManagedCheckouts(root); err == nil {
				t.Fatal("tampered Workbench-created provenance was accepted")
			}
		})
	}
}

func TestRunWithV020RoutesClosedShapesAndConvergesOrientation(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "workbench-fixture-library", fmt.Sprintf("amends %q\n", localV020RepositoryURI), map[string]string{
		".gitignore":                      ".agents/skills/\n",
		"skills/library-edit/SKILL.md":    "---\nname: library-edit\ndescription: Library editing skill.\nmetadata:\n  domain: engineering\n---\n\nCompose [`$library-support`](../library-support/SKILL.md).\n",
		"skills/library-support/SKILL.md": "---\nname: library-support\ndescription: Library support skill.\nmetadata:\n  domain: general\n---\n",
	})
	createRemote(t, root, remotes, "workbench-fixture-entry", fmt.Sprintf("amends %q\n\nscope = \"@workbench-entry\"\nincludes { [\"phosphorco/workbench-fixture-library\"] { skills { editing { names = Set(\"library-edit\") }; workbench { names = Set(\"library-edit\") } } } }\n", localV020PackageScopeURI), map[string]string{
		".gitignore":                   ".agents/skills/\n",
		"skills/entry-export/SKILL.md": "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: general\n---\n\nEntry-owned source skill.\n",
	})
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/v020\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/workbench-fixture-entry\" }\n", localV020SubjectURI))
	write(t, filepath.Join(workbench, "AGENTS.pkl"), fmt.Sprintf("amends %q\n\nprose = \"Fixture orientation.\"\n", localV020AgentInstructionsURI))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}

	first, err := RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err != nil {
		t.Fatal(err)
	}
	if first.ContractVersion != "0.2.0" {
		t.Fatalf("contract version = %q, want 0.2.0", first.ContractVersion)
	}
	if len(first.Resources) != 2 {
		t.Fatalf("resources = %#v", first.Resources)
	}
	identities := []string{first.Resources[0].Identity, first.Resources[1].Identity}
	slices.Sort(identities)
	wantIdentities := []string{"@workbench-entry", "phosphorco/workbench-fixture-library"}
	if !slices.Equal(identities, wantIdentities) {
		t.Fatalf("identities = %v, want %v", identities, wantIdentities)
	}
	for _, path := range []string{"pkg/@workbench-entry", "repos/workbench-fixture-library"} {
		if _, err := os.Stat(filepath.Join(workbench, filepath.FromSlash(path))); err != nil {
			t.Fatalf("canonical checkout %s: %v", path, err)
		}
	}
	entryRoot := filepath.Join(workbench, "pkg", "@workbench-entry")
	entrySourceBefore, err := os.ReadFile(filepath.Join(entryRoot, "skills", "entry-export", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"pkg/@workbench-entry/.agents/skills/library-edit/SKILL.md",
		"pkg/@workbench-entry/.agents/skills/library-support/SKILL.md",
		".agents/skills/entry-export/SKILL.md",
		".agents/skills/library-edit/SKILL.md",
		".agents/skills/library-support/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(workbench, filepath.FromSlash(path))); err != nil {
			t.Fatalf("projected selected skill %s: %v", path, err)
		}
	}
	for _, path := range []string{"pkg/@workbench-entry", "repos/workbench-fixture-library"} {
		if status := git(t, filepath.Join(workbench, filepath.FromSlash(path)), "status", "--porcelain=v1", "--untracked-files=all"); status != "" {
			t.Fatalf("generated skill projection entered Git-owned status for %s: %q", path, status)
		}
	}
	agentsBefore, err := os.ReadFile(filepath.Join(workbench, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, fact := range []string{"@workbench-entry", "phosphorco/workbench-fixture-entry", "repos/workbench-fixture-library", "workbench/v020", "pkg/@workbench-entry/skills", "repos/workbench-fixture-library/skills", ".agents/skills"} {
		if !strings.Contains(string(agentsBefore), fact) {
			t.Errorf("AGENTS.md lacks %q", fact)
		}
	}

	second, err := RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err != nil {
		t.Fatal(err)
	}
	if len(second.ChangedPaths) != 0 {
		t.Fatalf("second setup changed %#v", second.ChangedPaths)
	}
	agentsAfter, err := os.ReadFile(filepath.Join(workbench, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(agentsBefore, agentsAfter) {
		t.Fatal("AGENTS.md did not byte-converge")
	}
	entrySourceAfter, err := os.ReadFile(filepath.Join(entryRoot, "skills", "entry-export", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(entrySourceBefore, entrySourceAfter) {
		t.Fatal("Git-owned skill source changed while its repository received an editing projection")
	}
	if status := git(t, entryRoot, "status", "--porcelain=v1", "--untracked-files=all"); status != "" {
		t.Fatalf("converged projection entered source Git status: %q", status)
	}
}

func TestRunWithV020RefusesLateForeignSkillCollisionBeforeGeneratedMutation(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "workbench-fixture-entry", fmt.Sprintf("amends %q\n\nscope = \"@workbench-entry\"\nincludes { [\"phosphorco/workbench-fixture-library\"] {} }\n", localV020PackageScopeURI), map[string]string{
		".gitignore":                   ".agents/skills/\n",
		"skills/entry-export/SKILL.md": "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: engineering\n---\n\nEntry source.\n",
	})
	createRemote(t, root, remotes, "workbench-fixture-library", fmt.Sprintf("amends %q\n\nincludes { [\"phosphorco/workbench-fixture-entry\"] { skills { editing { names = Set(\"entry-export\") } } } }\n", localV020RepositoryURI), map[string]string{
		".gitignore": ".agents/skills/\n",
	})
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	branch := "workbench/skill-collision"
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = %q; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/workbench-fixture-entry\" }\n", localV020SubjectURI, branch))
	for _, checkout := range []struct {
		github string
		path   string
	}{
		{"workbench-fixture-entry", "pkg/@workbench-entry"},
		{"workbench-fixture-library", "repos/workbench-fixture-library"},
	} {
		target := filepath.Join(workbench, filepath.FromSlash(checkout.path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, root, "clone", "https://github.com/phosphorco/"+checkout.github, target)
		git(t, target, "checkout", "-b", branch)
	}
	entry := filepath.Join(workbench, "pkg", "@workbench-entry")
	library := filepath.Join(workbench, "repos", "workbench-fixture-library")
	write(t, filepath.Join(library, ".agents", "skills", "entry-export", "SKILL.md"), "foreign bytes\n")
	if status := git(t, library, "status", "--porcelain=v1", "--untracked-files=all"); status != "" {
		t.Fatalf("collision fixture is not ignored: %q", status)
	}

	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	beforeEntry := exactGitSnapshot(t, entry)
	beforeLibrary := exactGitSnapshot(t, library)
	beforeVisible := readVisibleTree(t, workbench)
	if _, err := RunWith(context.Background(), workbench, NewToolchain(evaluator, bun)); err == nil || !strings.Contains(err.Error(), "foreign projection") {
		t.Fatalf("late foreign projection error = %v", err)
	}
	afterEntry := exactGitSnapshot(t, entry)
	afterLibrary := exactGitSnapshot(t, library)
	afterVisible := readVisibleTree(t, workbench)
	if !reflect.DeepEqual(beforeEntry, afterEntry) || !reflect.DeepEqual(beforeLibrary, afterLibrary) || !reflect.DeepEqual(beforeVisible, afterVisible) {
		t.Fatalf("late foreign collision mutated setup state:\nentry before=%#v\nentry after=%#v\nlibrary before=%#v\nlibrary after=%#v", beforeEntry, afterEntry, beforeLibrary, afterLibrary)
	}
}

func TestRunRefusesLaterInvalidCatalogBeforeAnyCanonicalMutation(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "entry", fmt.Sprintf("amends %q\n\nscope = \"@entry\"\nincludes { [\"phosphorco/library\"] {} }\n", localV020PackageScopeURI), map[string]string{
		"skills/entry-skill/SKILL.md": "---\nname: entry-skill\ndescription: Entry.\nmetadata:\n  domain: general\n---\n",
	})
	createRemote(t, root, remotes, "library", fmt.Sprintf("amends %q\n", localV020RepositoryURI), map[string]string{
		"skills/broken/SKILL.md": "---\nname: broken\ndescription: Broken.\nmetadata:\n  domain: engineering\n---\n\nRead [missing](references/missing.md).\n",
	})
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/catalog-preflight\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/entry\" }\n", localV020SubjectURI))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	before := readVisibleTree(t, workbench)
	_, err = RunWith(context.Background(), workbench, NewToolchain(evaluator, "/must/not/run/bun"))
	if err == nil {
		t.Fatal("invalid later catalog was accepted")
	}
	for _, fact := range []string{"phosphorco/library:broken/SKILL.md", "missing link target references/missing.md"} {
		if !strings.Contains(err.Error(), fact) {
			t.Fatalf("catalog refusal %q omits %q", err, fact)
		}
	}
	if after := readVisibleTree(t, workbench); !reflect.DeepEqual(after, before) {
		t.Fatalf("invalid catalog mutated Workbench root: before=%#v after=%#v", before, after)
	}
	for _, target := range []string{"pkg/@entry", "repos/library", ".workbench"} {
		if _, statErr := os.Lstat(filepath.Join(workbench, filepath.FromSlash(target))); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("invalid catalog created target %q: %v", target, statErr)
		}
	}
}

func TestRunCarriesCatalogWarningsWithoutBlockingSetup(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "entry", fmt.Sprintf("amends %q\n\nscope = \"@entry\"\nincludes { [\"phosphorco/library\"] { skills { workbench { names = Set(\"warning-skill\") } } } }\n", localV020PackageScopeURI), map[string]string{
		"skills/alpha-warning/SKILL.md": "---\nname: alpha-warning\ndescription: \"\"\nmetadata:\n  domain: general\n---\n",
	})
	createRemote(t, root, remotes, "library", fmt.Sprintf("amends %q\n", localV020RepositoryURI), map[string]string{
		"skills/warning-skill/SKILL.md": "---\nname: warning-skill\ndescription: \"\"\nmetadata:\n  domain: general\n---\n",
	})
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/warnings\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/entry\" }\n", localV020SubjectURI))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunWith(context.Background(), workbench, NewToolchain(evaluator, bun))
	if err != nil {
		t.Fatal(err)
	}
	want := []skills.Diagnostic{
		{Source: "phosphorco/entry", Path: "alpha-warning/SKILL.md", Message: "frontmatter description is missing or empty"},
		{Source: "phosphorco/library", Path: "warning-skill/SKILL.md", Message: "frontmatter description is missing or empty"},
	}
	if !reflect.DeepEqual(result.SkillWarnings, want) {
		t.Fatalf("setup warnings = %#v, want %#v", result.SkillWarnings, want)
	}
}

func TestRunUsesDirtyExistingSubjectSkillSourceWithoutRemoteSubstitution(t *testing.T) {
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "entry", fmt.Sprintf("amends %q\n\nscope = \"@entry\"\nincludes { [\"phosphorco/library\"] { skills { workbench { names = Set(\"local-skill\") } } } }\n", localV020PackageScopeURI), nil)
	createRemote(t, root, remotes, "library", fmt.Sprintf("amends %q\n", localV020RepositoryURI), map[string]string{
		"skills/local-skill/SKILL.md": "---\nname: local-skill\ndescription: Local skill.\nmetadata:\n  domain: general\n---\n\nRemote bytes.\n",
	})
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"workbench/local-skill\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/entry\" }\n", localV020SubjectURI))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	toolchain := NewToolchain(evaluator, bun)
	if _, err := RunWith(context.Background(), workbench, toolchain); err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(workbench, "repos", "library")
	source := filepath.Join(library, "skills", "local-skill", "SKILL.md")
	committedBytes := "---\nname: local-skill\ndescription: Local skill.\nmetadata:\n  domain: general\n---\n\nLocal-only Subject commit.\n"
	write(t, source, committedBytes)
	git(t, library, "add", "skills/local-skill/SKILL.md")
	git(t, library, "-c", "user.email=setup@example.invalid", "-c", "user.name=Setup Test", "commit", "-m", "local Subject skill")
	localHead := git(t, library, "rev-parse", "HEAD")
	git(t, library, "checkout", "main")
	if err := os.Remove(filepath.Join(workbench, ".workbench", "managed-checkouts.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := RunWith(context.Background(), workbench, toolchain); err != nil {
		t.Fatal(err)
	}
	if branch := git(t, library, "branch", "--show-current"); branch != "workbench/local-skill" {
		t.Fatalf("selected branch = %q", branch)
	}
	if head := git(t, library, "rev-parse", "HEAD"); head != localHead {
		t.Fatalf("selected local Subject HEAD = %q, want %q", head, localHead)
	}
	if projected := string(mustRead(t, filepath.Join(workbench, ".agents", "skills", "local-skill", "SKILL.md"))); projected != committedBytes {
		t.Fatalf("projected local-only commit = %q", projected)
	}

	localBytes := "---\nname: local-skill\ndescription: Local skill.\nmetadata:\n  domain: general\n---\n\nDirty local Subject bytes.\n"
	write(t, source, localBytes)
	statusBefore := git(t, library, "status", "--porcelain=v1", "--untracked-files=all")
	headBefore := git(t, library, "rev-parse", "HEAD")
	if _, err := RunWith(context.Background(), workbench, toolchain); err != nil {
		t.Fatal(err)
	}
	projected := mustRead(t, filepath.Join(workbench, ".agents", "skills", "local-skill", "SKILL.md"))
	if string(projected) != localBytes {
		t.Fatalf("projected bytes = %q, want dirty local Subject bytes", projected)
	}
	if statusAfter := git(t, library, "status", "--porcelain=v1", "--untracked-files=all"); statusAfter != statusBefore {
		t.Fatalf("dirty source status changed: before %q after %q", statusBefore, statusAfter)
	}
	if headAfter := git(t, library, "rev-parse", "HEAD"); headAfter != headBefore {
		t.Fatalf("dirty source HEAD changed: before %q after %q", headBefore, headAfter)
	}
}

func TestProjectSkillsV020ReconcilesOwnedClosureWithoutConsumingSourceOrContext(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "pkg", "@workbench-entry")
	library := filepath.Join(root, "repos", "workbench-fixture-library")
	for _, repository := range []struct {
		path   string
		github string
	}{{entry, "phosphorco/workbench-fixture-entry"}, {library, "phosphorco/workbench-fixture-library"}} {
		if err := os.MkdirAll(repository.path, 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, repository.path, "init", "-b", "main")
		git(t, repository.path, "config", "user.email", "setup@example.invalid")
		git(t, repository.path, "config", "user.name", "Setup Test")
		git(t, repository.path, "remote", "add", "origin", "https://github.com/"+repository.github)
		write(t, filepath.Join(repository.path, ".gitignore"), ".agents/skills/\n")
	}
	entrySource := "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: general\n---\n\nEntry-owned source skill.\n"
	write(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"), entrySource)
	write(t, filepath.Join(library, "skills", "library-edit", "SKILL.md"), "---\nname: library-edit\ndescription: Library editing skill.\nmetadata:\n  domain: engineering\n---\n\nCompose [`$library-support`](../library-support/SKILL.md).\n")
	write(t, filepath.Join(library, "skills", "library-support", "SKILL.md"), "---\nname: library-support\ndescription: Library support skill.\nmetadata:\n  domain: general\n---\n")
	for _, repository := range []string{entry, library} {
		git(t, repository, "add", ".")
		git(t, repository, "commit", "-m", "author source skills")
	}
	contextSibling := filepath.Join(entry, ".agents", "skills", "context-owned", "SKILL.md")
	write(t, contextSibling, "context-owned sibling\n")
	retiredContextSibling := filepath.Join(library, ".agents", "skills", "library-context", "SKILL.md")
	write(t, retiredContextSibling, "library context-owned sibling\n")
	selection := contract.SkillSelection{Names: []string{"library-edit"}}
	entryExportSelection := contract.SkillSelection{Names: []string{"entry-export"}}
	resources := []Resource{
		{
			Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry",
			Includes: []contract.SkillPolicy{{Editing: &selection, Workbench: &selection}},
		},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library", Includes: []contract.SkillPolicy{{Editing: &entryExportSelection}}},
	}

	plan, err := planSkills(root, resources, managedCheckoutReceipt{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"pkg/@workbench-entry/.agents/skills/library-edit/SKILL.md",
		"pkg/@workbench-entry/.agents/skills/library-support/SKILL.md",
		"repos/workbench-fixture-library/.agents/skills/entry-export/SKILL.md",
		".agents/skills/entry-export/SKILL.md",
		".agents/skills/library-edit/SKILL.md",
		".agents/skills/library-support/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			t.Fatalf("selected composition closure %s: %v", path, err)
		}
	}
	if got := string(mustRead(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"))); got != entrySource {
		t.Fatalf("Git-owned source changed: %q", got)
	}

	remaining := []Resource{{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry"}}
	previous := managedCheckoutReceipt{Version: 1, Resources: []receiptResource{
		{Identity: "@workbench-entry", GitHub: "phosphorco/workbench-fixture-entry", Shape: contract.ResourceShape{Kind: contract.PackageScopeShape, Scope: "@workbench-entry"}, CanonicalPath: "pkg/@workbench-entry"},
		{Identity: "phosphorco/workbench-fixture-library", GitHub: "phosphorco/workbench-fixture-library", Shape: contract.ResourceShape{Kind: contract.RepositoryShape}, CanonicalPath: "repos/workbench-fixture-library"},
	}}
	plan, err = planSkills(root, remaining, previous)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"pkg/@workbench-entry/.agents/skills/library-edit",
		"pkg/@workbench-entry/.agents/skills/library-support",
		"repos/workbench-fixture-library/.agents/skills/entry-export",
		".agents/skills/library-edit",
		".agents/skills/library-support",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("stale Workbench-owned projection %s remains: %v", path, err)
		}
	}
	if projected := string(mustRead(t, filepath.Join(root, ".agents", "skills", "entry-export", "SKILL.md"))); projected != entrySource {
		t.Fatalf("remaining flat root skill = %q, want entry source", projected)
	}
	if got := string(mustRead(t, contextSibling)); got != "context-owned sibling\n" {
		t.Fatalf("context-owned sibling changed: %q", got)
	}
	if got := string(mustRead(t, retiredContextSibling)); got != "library context-owned sibling\n" {
		t.Fatalf("retired member context-owned sibling changed: %q", got)
	}
	if got := string(mustRead(t, filepath.Join(library, "skills", "library-edit", "SKILL.md"))); !strings.Contains(got, "library-support") {
		t.Fatalf("retired member Git-owned source changed: %q", got)
	}
	if info, err := os.Stat(library); err != nil || !info.IsDir() {
		t.Fatalf("ordinary member removal deleted retired checkout: %v", err)
	}
	if got := string(mustRead(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"))); got != entrySource {
		t.Fatalf("deselection consumed Git-owned source: %q", got)
	}
}

func TestProjectSkillsV020RefusesSymlinkedRetiredCheckoutWithoutMutation(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "pkg", "@workbench-entry")
	library := filepath.Join(root, "repos", "workbench-fixture-library")
	write(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"), "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: engineering\n---\n\nEntry source.\n")
	selection := contract.SkillSelection{Names: []string{"entry-export"}}
	resources := []Resource{
		{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry"},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library", Includes: []contract.SkillPolicy{{Editing: &selection}}},
	}
	plan, err := planSkills(root, resources, managedCheckoutReceipt{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external-library")
	if err := os.Rename(library, external); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, library); err != nil {
		t.Fatal(err)
	}
	previous := managedCheckoutReceipt{Version: 1, Resources: []receiptResource{{
		Identity: "phosphorco/workbench-fixture-library", GitHub: "phosphorco/workbench-fixture-library",
		Shape: contract.ResourceShape{Kind: contract.RepositoryShape}, CanonicalPath: "repos/workbench-fixture-library",
	}}}
	beforeExternal := readTree(t, external)
	beforeLink, err := os.Readlink(library)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := planSkills(root, resources[:1], previous); err == nil || !strings.Contains(err.Error(), "not a real directory") {
		t.Fatalf("symlinked retired checkout error = %v", err)
	}
	afterExternal := readTree(t, external)
	afterLink, err := os.Readlink(library)
	if err != nil {
		t.Fatal(err)
	}
	if beforeLink != afterLink || !reflect.DeepEqual(beforeExternal, afterExternal) {
		t.Fatal("symlinked retired checkout refusal mutated the link target")
	}
}

func TestProjectSkillsV020RefusesRetiredCheckoutWithWrongOriginWithoutMutation(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "pkg", "@workbench-entry")
	library := filepath.Join(root, "repos", "workbench-fixture-library")
	write(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"), "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: engineering\n---\n\nEntry source.\n")
	if err := os.MkdirAll(library, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, library, "init", "-b", "main")
	git(t, library, "config", "user.email", "setup@example.invalid")
	git(t, library, "config", "user.name", "Setup Test")
	git(t, library, "remote", "add", "origin", "https://github.com/someone-else/workbench-fixture-library")
	write(t, filepath.Join(library, ".gitignore"), ".agents/skills/\n")
	git(t, library, "add", ".gitignore")
	git(t, library, "commit", "-m", "initialize wrong checkout")
	selection := contract.SkillSelection{Names: []string{"entry-export"}}
	resources := []Resource{
		{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry"},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library", Includes: []contract.SkillPolicy{{Editing: &selection}}},
	}
	plan, err := planSkills(root, resources, managedCheckoutReceipt{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	previous := managedCheckoutReceipt{Version: 1, Resources: []receiptResource{{
		Identity: "phosphorco/workbench-fixture-library", GitHub: "phosphorco/workbench-fixture-library",
		Shape: contract.ResourceShape{Kind: contract.RepositoryShape}, CanonicalPath: "repos/workbench-fixture-library",
	}}}
	beforeTree := readTree(t, root)
	beforeGit := exactGitSnapshot(t, library)
	if _, err := planSkills(root, resources[:1], previous); err == nil || !strings.Contains(err.Error(), "has origin") {
		t.Fatalf("wrong-origin retired checkout error = %v", err)
	}
	afterGit := exactGitSnapshot(t, library)
	afterTree := readTree(t, root)
	if !reflect.DeepEqual(beforeGit, afterGit) || !reflect.DeepEqual(beforeTree, afterTree) {
		t.Fatal("wrong-origin retired checkout refusal mutated state")
	}
}

func TestProjectSkillsV020RefusesForeignSelectedNameWithoutMutation(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "pkg", "@workbench-entry")
	library := filepath.Join(root, "repos", "workbench-fixture-library")
	write(t, filepath.Join(entry, "skills", "entry-export", "SKILL.md"), "---\nname: entry-export\ndescription: Entry export skill.\nmetadata:\n  domain: engineering\n---\n\nEntry source.\n")
	write(t, filepath.Join(library, ".agents", "skills", "entry-export", "SKILL.md"), "foreign bytes\n")
	selection := contract.SkillSelection{Names: []string{"entry-export"}}
	resources := []Resource{
		{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry"},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library", Includes: []contract.SkillPolicy{{Editing: &selection}}},
	}
	before := readTree(t, root)
	if _, err := planSkills(root, resources, managedCheckoutReceipt{Version: 1}); err == nil || !strings.Contains(err.Error(), "foreign projection") {
		t.Fatalf("foreign selected-name error = %v", err)
	}
	after := readTree(t, root)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("foreign collision mutated the Workbench:\nbefore=%#v\nafter=%#v", before, after)
	}
}

func TestProjectSkillsV020RefusesTrackedForgedOwnershipWithoutMutation(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "pkg", "@workbench-entry")
	library := filepath.Join(root, "repos", "workbench-fixture-library")
	for _, repository := range []string{entry, library} {
		if err := os.MkdirAll(repository, 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, repository, "init", "-b", "main")
		git(t, repository, "config", "user.email", "setup@example.invalid")
		git(t, repository, "config", "user.name", "Setup Test")
		write(t, filepath.Join(repository, ".gitignore"), ".agents/skills/\n")
	}
	write(t, filepath.Join(library, "skills", "library-edit", "SKILL.md"), "---\nname: library-edit\ndescription: Library editing skill.\nmetadata:\n  domain: engineering\n---\n\nLibrary source.\n")
	for _, repository := range []string{entry, library} {
		git(t, repository, "add", ".")
		git(t, repository, "commit", "-m", "declare resource skill source")
	}
	selection := contract.SkillSelection{Names: []string{"library-edit"}}
	selectedResources := []Resource{
		{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry", Includes: []contract.SkillPolicy{{Editing: &selection}}},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library"},
	}
	plan, err := planSkills(root, selectedResources, managedCheckoutReceipt{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	git(t, entry, "add", "-f", ".agents/skills/.workbench-owned.json", ".agents/skills/library-edit")
	git(t, entry, "commit", "-m", "forge tracked Workbench ownership")

	beforeTree := readTree(t, root)
	beforeGit := exactGitSnapshot(t, entry)
	deselectedResources := []Resource{
		{Identity: "@workbench-entry", CanonicalPath: "pkg/@workbench-entry"},
		{Identity: "phosphorco/workbench-fixture-library", CanonicalPath: "repos/workbench-fixture-library"},
	}
	if _, err := planSkills(root, deselectedResources, managedCheckoutReceipt{Version: 1}); err == nil || !strings.Contains(err.Error(), "tracked") {
		t.Fatalf("tracked forged ownership error = %v", err)
	}
	afterGit := exactGitSnapshot(t, entry)
	afterTree := readTree(t, root)
	if !reflect.DeepEqual(beforeGit, afterGit) || !reflect.DeepEqual(beforeTree, afterTree) {
		paths := make(map[string]struct{}, len(beforeTree)+len(afterTree))
		for path := range beforeTree {
			paths[path] = struct{}{}
		}
		for path := range afterTree {
			paths[path] = struct{}{}
		}
		var changes []string
		for path := range paths {
			before, wasPresent := beforeTree[path]
			after, isPresent := afterTree[path]
			if wasPresent && isPresent && before == after {
				continue
			}
			beforeHash, afterHash := "absent", "absent"
			if wasPresent {
				digest := sha256.Sum256([]byte(before))
				beforeHash = hex.EncodeToString(digest[:])
			}
			if isPresent {
				digest := sha256.Sum256([]byte(after))
				afterHash = hex.EncodeToString(digest[:])
			}
			changes = append(changes, fmt.Sprintf("%s before=%s after=%s", path, beforeHash, afterHash))
		}
		slices.Sort(changes)
		t.Fatalf("tracked forged ownership refusal mutated state:\nGit before=%#v\nGit after=%#v\nTree changes:\n%s", beforeGit, afterGit, strings.Join(changes, "\n"))
	}
}

func TestExactGitSnapshotIsPureAndDetectsRawIndexMutation(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-b", "main")
	git(t, root, "config", "user.email", "snapshot@example.invalid")
	git(t, root, "config", "user.name", "Snapshot Test")
	tracked := filepath.Join(root, "tracked.txt")
	write(t, tracked, "stable bytes\n")
	git(t, root, "add", "tracked.txt")
	git(t, root, "commit", "-m", "establish tracked state")

	setTrackedTime := func(offset time.Duration) {
		t.Helper()
		changed := time.Now().Add(offset)
		if err := os.Chtimes(tracked, changed, changed); err != nil {
			t.Fatal(err)
		}
	}

	setTrackedTime(2 * time.Hour)
	oldBefore := rawIndexDigest(t, root)
	oldObserver := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all")
	oldObserver.Dir = root
	oldObserver.Env = testGitEnvironment("1")
	if output, err := oldObserver.CombinedOutput(); err != nil {
		t.Fatalf("run prior status observer: %v\n%s", err, output)
	}
	if oldAfter := rawIndexDigest(t, root); oldAfter == oldBefore {
		t.Fatal("causal witness did not reproduce optional status refreshing raw index bytes")
	}

	setTrackedTime(4 * time.Hour)
	pureBefore := rawIndexDigest(t, root)
	baseline := exactGitSnapshot(t, root)
	if pureAfter := rawIndexDigest(t, root); pureAfter != pureBefore {
		t.Fatalf("exact Git observer changed raw index digest from %s to %s", pureBefore, pureAfter)
	}

	setTrackedTime(6 * time.Hour)
	git(t, root, "update-index", "--refresh")
	changed := exactGitSnapshot(t, root)
	if baseline.IndexDigest == changed.IndexDigest {
		t.Fatal("deliberate raw index mutation was not detected")
	}
	if baseline.Git != changed.Git || baseline.Index != changed.Index {
		t.Fatalf("stat-only index mutation changed semantic Git state:\nbefore=%#v\nafter=%#v", baseline, changed)
	}
}

func TestRetiredV010SkillSourceRefusesWithRecreationGuidance(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".agents", "skills", "retired", "SKILL.md"), "legacy source\n")
	resources := []Resource{{Identity: "@entry", GitHub: "phosphorco/entry", CanonicalPath: "pkg/@entry"}}
	err := rejectRetiredV010SkillSources(resources, map[string]string{"@entry": root})
	if err == nil {
		t.Fatal("retired 0.1 source was consumed")
	}
	for _, fact := range []string{"phosphorco/entry:.agents/skills/retired/SKILL.md", "recreate", "skills/retired/SKILL.md"} {
		if !strings.Contains(err.Error(), fact) {
			t.Fatalf("legacy refusal %q omits %q", err, fact)
		}
	}
}

func TestCatalogReobservationRefusesStaleBytes(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "skills", "stable", "SKILL.md"), "before\n")
	digest, _, err := observeCatalogTree(filepath.Join(root, "skills"))
	if err != nil {
		t.Fatal(err)
	}
	observation := catalogObservation{identity: "phosphorco/resource", root: filepath.Join(root, "skills"), digest: digest}
	write(t, filepath.Join(root, "skills", "stable", "SKILL.md"), "after\n")
	if err := reobserveCatalogs([]catalogObservation{observation}); err == nil || !strings.Contains(err.Error(), "changed after preflight") {
		t.Fatalf("stale catalog refusal = %v", err)
	}
}

func TestRunWithRefusesAmbientBunAuthority(t *testing.T) {
	evaluator, err := evaluate.NewEvaluator("/does/not/need/to/run/pkl")
	if err != nil {
		t.Fatal(err)
	}
	_, err = RunWith(context.Background(), t.TempDir(), NewToolchain(evaluator, "bun"))
	if err == nil || !strings.Contains(err.Error(), "exact absolute path") {
		t.Fatalf("RunWith relative Bun error = %v", err)
	}
}

func TestManagedCheckoutReceiptKeepsOrphanProvenanceWithoutDeleting(t *testing.T) {
	root := t.TempDir()
	orphanPath := filepath.Join(root, "repos", "retired")
	if err := os.MkdirAll(orphanPath, 0o755); err != nil {
		t.Fatal(err)
	}
	previous := managedCheckoutReceipt{Version: 1, Resources: []receiptResource{{
		Identity: "phosphorco/retired", GitHub: "phosphorco/retired",
		Shape:         contract.ResourceShape{Kind: contract.RepositoryShape},
		CanonicalPath: "repos/retired", CreatedByWorkbench: true,
	}}}
	if _, err := writeManagedCheckoutReceipt(root, nil, previous, nil); err != nil {
		t.Fatal(err)
	}
	loadedPlan, err := preflightManagedCheckoutMigration(root)
	if err != nil {
		t.Fatal(err)
	}
	loaded := loadedPlan.receipt
	orphans, err := reportOrphans(root, nil, loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(orphans) != 1 || orphans[0].Path != orphanPath {
		t.Fatalf("orphans = %#v", orphans)
	}
	if _, err := os.Stat(orphanPath); err != nil {
		t.Fatalf("ordinary receipt/report removed checkout: %v", err)
	}
	managed, err := ReadManagedCheckouts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(managed) != 1 || !managed[0].CreatedByWorkbench {
		t.Fatalf("managed provenance = %#v", managed)
	}
}

type setupFixture struct {
	workbench string
}

func newSetupFixture(t *testing.T) setupFixture {
	t.Helper()
	root := t.TempDir()
	remotes := filepath.Join(root, "remotes")
	if err := os.MkdirAll(remotes, 0o755); err != nil {
		t.Fatal(err)
	}
	createRemote(t, root, remotes, "community-packages", fmt.Sprintf("amends %q\n\nscope = \"@phosphorco\"\n", localRepositoryURI))
	createRemote(t, root, remotes, "basindb", fmt.Sprintf("amends %q\n\nscope = \"@basindb\"\nincludes { [\"@phosphorco\"] { github = \"phosphorco/community-packages\" } }\n", localRepositoryURI))
	workbench := filepath.Join(root, "workbench")
	if err := os.MkdirAll(workbench, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"local/meaningful-slice\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/basindb\" }\n", localSubjectURI))
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
	return setupFixture{workbench: workbench}
}

func createRemote(t *testing.T, root string, remotes string, name string, declaration string, fileSets ...map[string]string) {
	t.Helper()
	seed := filepath.Join(root, "seeds", name)
	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, seed, "init", "-b", "main")
	git(t, seed, "config", "user.email", "setup@example.invalid")
	git(t, seed, "config", "user.name", "Setup Test")
	write(t, filepath.Join(seed, "workbench.pkl"), declaration)
	for _, files := range fileSets {
		for path, contents := range files {
			write(t, filepath.Join(seed, filepath.FromSlash(path)), contents)
		}
	}
	git(t, seed, "add", ".")
	git(t, seed, "commit", "-m", "declare resource")
	git(t, root, "clone", "--bare", seed, filepath.Join(remotes, name))
}

type snapshot struct {
	head   string
	branch string
	refs   string
	status string
}

type exactSnapshot struct {
	Git         snapshot
	Index       string
	IndexDigest string
}

func exactGitSnapshot(t *testing.T, root string) exactSnapshot {
	t.Helper()
	before := rawIndexDigest(t, root)
	result := exactSnapshot{
		Git:         gitSnapshot(t, root),
		Index:       git(t, root, "ls-files", "--stage"),
		IndexDigest: before,
	}
	if after := rawIndexDigest(t, root); after != before {
		t.Fatalf("exact Git observation changed raw index digest from %s to %s", before, after)
	}
	return result
}

func rawIndexDigest(t *testing.T, root string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(contents))
}

func gitSnapshot(t *testing.T, root string) snapshot {
	t.Helper()
	return snapshot{
		head:   git(t, root, "rev-parse", "HEAD"),
		branch: git(t, root, "branch", "--show-current"),
		refs:   git(t, root, "show-ref"),
		status: git(t, root, "status", "--porcelain=v1", "--untracked-files=all"),
	}
}

func git(t *testing.T, root string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = root
	command.Env = testGitEnvironment("0")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

func testGitEnvironment(optionalLocks string) []string {
	environment := make([]string, 0, len(os.Environ())+3)
	for _, variable := range os.Environ() {
		if strings.HasPrefix(variable, "GIT_OPTIONAL_LOCKS=") {
			continue
		}
		environment = append(environment, variable)
	}
	return append(environment,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS="+optionalLocks,
	)
}

func write(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		result[filepath.ToSlash(relative)] = string(contents)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func readVisibleTree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		result[filepath.ToSlash(relative)] = string(contents)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestHostLocalExecutionSchemaBothRepositoryShapes(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	fixture := strings.Replace(buildablePklFixture, "inputDetection =", "buildInputBinding = \"observed-v1\"\n    localExecution = \"host-observed-v1\"\n    inputDetection =", 1)
	for _, tc := range []struct {
		name, uri, prefix string
		scope             bool
	}{
		{name: "repository", uri: localV0120RepositoryURI},
		{name: "package-scope", uri: localV0120PackageScopeURI, prefix: `scope = "@fixture"`, scope: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := []byte(fmt.Sprintf("amends %q\n%s\n%s", tc.uri, tc.prefix, fixture))
			declaration, err := EvaluateCurrentDeclaration(t.Context(), evaluator, source)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(declaration.Buildables["hello"])
			if err != nil {
				t.Fatal(err)
			}
			var value map[string]any
			if err := json.Unmarshal(data, &value); err != nil {
				t.Fatal(err)
			}
			if value["localExecution"] != "host-observed-v1" {
				t.Fatalf("projection lost host-local scope: %s", data)
			}
		})
	}
}

func TestCurrentSubjectSetupProjectsHostLocalBuildable(t *testing.T) {
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun unavailable")
	}
	pkl, err = filepath.Abs(pkl)
	if err != nil {
		t.Fatal(err)
	}
	bun, err = filepath.Abs(bun)
	if err != nil {
		t.Fatal(err)
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	declaration := fmt.Sprintf(`amends "workbench-contract:/0.12.0/Repository.pkl"
packages {
  ["@host-local/fixture"] { devDependencies { ["typescript"] = "5.9.3" } }
}
buildables {
  ["hello"] = new Buildable {
    buildInputBinding = "observed-v1"
    localExecution = "host-observed-v1"
    inputDetection = new GitHeadTreeInputDetection { paths { "producer.txt"; "producer.sh" } }
    buildCommand = new BuildCommand { executable = "sh"; arguments { "producer.sh" } }
    manifest = new ManifestContract { schemaVersion = 1; kind = "hello-manifest"; contractId = "hello-v1" }
    candidates {
      new BuildableCandidate { root = ".local-build/hello"; inputStrategy = "gitWorktree"; invalidRemedy = "Rebuild it." }
      new BuildableCandidate { root = ".ci-build/hello"; inputStrategy = "gitHeadTree"; invalidRemedy = "Restore it." }
    }
    platforms {
      ["host-native"] = new BuildablePlatformOutput { os { %q }; arch { %q }; path = "bin/hello" }
      ["fixture-foreign"] = new BuildablePlatformOutput { os { "fixture-foreign" }; arch { "fixture-foreign" }; path = "bin/foreign" }
    }
  }
}
`, runtime.GOOS, runtime.GOARCH)
	producer := `#!/bin/sh
set -eu
value=$(cat producer.txt)
mkdir -p "$WORKBENCH_BUILDABLE_CANDIDATE_ROOT/bin"
printf '#!/bin/sh\nprintf "%%s\n" "%s"\n' "$value" > "$WORKBENCH_BUILDABLE_CANDIDATE_ROOT/bin/hello"
chmod +x "$WORKBENCH_BUILDABLE_CANDIDATE_ROOT/bin/hello"
printf '%s\n' '{"source":{},"capabilities":[]}' > "$WORKBENCH_BUILDABLE_CANDIDATE_ROOT/.workbench-buildable-source.json"
`
	for _, tc := range []struct {
		name, subject string
		mismatch      bool
	}{
		{name: "older Subject refuses current repository", subject: localV061SubjectURI, mismatch: true},
		{name: "current Subject projects and resolves", subject: "workbench-contract:/0.12.0/WorkbenchSubject.pkl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			remotes := filepath.Join(root, "remotes")
			if err := os.MkdirAll(remotes, 0o755); err != nil {
				t.Fatal(err)
			}
			createRemote(t, root, remotes, "host-local-fixture", declaration, map[string]string{
				"producer.txt": "A\n",
				"producer.sh":  producer,
				"src/index.ts": "export const fixture = true\n",
			})
			t.Setenv("GIT_ALLOW_PROTOCOL", "file")
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+filepath.ToSlash(remotes)+"/.insteadOf")
			t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/phosphorco/")
			workbench := filepath.Join(root, "workbench")
			if err := os.MkdirAll(workbench, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(workbench, "workbench-subject.pkl"), fmt.Sprintf("amends %q\n\nworkLine { branch = \"local/meaningful-slice\"; baseBranch = \"main\" }\nentrypoints { \"https://github.com/phosphorco/host-local-fixture\" }\n", tc.subject))
			result, err := RunWith(t.Context(), workbench, NewToolchain(evaluator, bun))
			if tc.mismatch {
				if err == nil || !strings.Contains(err.Error(), "declaration is 0.12.0, want exact 0.6.1") {
					t.Fatalf("version mismatch = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.ContractVersion != "0.12.0" {
				t.Fatalf("contract version = %q", result.ContractVersion)
			}
			var projection buildable.Projection
			if err := json.Unmarshal(mustRead(t, filepath.Join(workbench, buildable.ProjectionPath)), &projection); err != nil {
				t.Fatal(err)
			}
			entry, ok := projection.Buildables["hello"]
			if !ok || projection.SchemaDigest != buildable.ProjectionSchemaDigest || entry.Declaration.LocalExecution == nil || *entry.Declaration.LocalExecution != "host-observed-v1" {
				t.Fatalf("setup projection = %#v", projection)
			}
			if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
				t.Skip("fixture executes a Unix shell script")
			}
			owner := filepath.Join(workbench, filepath.FromSlash(entry.Owner.RepositoryPath))
			if err := buildable.BuildDeclared(t.Context(), owner, "hello", entry.Declaration, "host-native"); err != nil {
				t.Fatal(err)
			}
			resolved, err := buildable.ResolvePlatform(t.Context(), workbench, "hello", "host-native")
			if err != nil {
				t.Fatal(err)
			}
			if resolved.LocalExecution != "host-observed-v1" || len(resolved.Outputs) != 1 {
				t.Fatalf("resolution = %#v", resolved)
			}
			output, err := exec.Command(resolved.Outputs[0].Path).Output()
			if err != nil || string(output) != "A\n" {
				t.Fatalf("output = %q, %v", output, err)
			}
		})
	}
}

func TestPublished010And011HistoricalSchemaBytesAndLocalAdmission(t *testing.T) {
	for name, expected := range map[string]string{
		"Repository.pkl":             "7fe56f9656ca7ff5ead5d0185e117ab4904711b3d590aa6eb618735f2cbbf11e",
		"PackageScopeRepository.pkl": "49f596edbe7a51e4efbedcf63d68bc1c3b4dc09addbadc089e068ad1965becb1",
	} {
		data, err := os.ReadFile(filepath.Join("historical", "0.10.0", name))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		if hex.EncodeToString(digest[:]) != expected {
			t.Fatalf("published 0.10 and 0.11 %s bytes changed", name)
		}
	}
	pkl, err := exec.LookPath("pkl")
	if err != nil {
		t.Skip("pkl unavailable")
	}
	evaluator, err := evaluate.NewEvaluator(pkl)
	if err != nil {
		t.Fatal(err)
	}
	observed := strings.Replace(buildablePklFixture, "inputDetection =", "buildInputBinding = \"observed-v1\"\n    inputDetection =", 1)
	host := strings.Replace(observed, "inputDetection =", "localExecution = \"host-observed-v1\"\n    inputDetection =", 1)
	for _, tc := range []struct{ uri, prefix string }{
		{"workbench-contract:/0.10.0/Repository.pkl", ""},
		{"workbench-contract:/0.10.0/PackageScopeRepository.pkl", `scope = "@fixture"`},
		{"workbench-contract:/0.11.0/Repository.pkl", ""},
		{"workbench-contract:/0.11.0/PackageScopeRepository.pkl", `scope = "@fixture"`},
	} {
		t.Run(tc.uri, func(t *testing.T) {
			source := []byte(fmt.Sprintf("amends %q\n%s\n%s", tc.uri, tc.prefix, observed))
			if _, err := EvaluateCurrentDeclaration(t.Context(), evaluator, source); err != nil {
				t.Fatalf("historical observed binding refused: %v", err)
			}
			source = []byte(fmt.Sprintf("amends %q\n%s\n%s", tc.uri, tc.prefix, host))
			if _, err := EvaluateCurrentDeclaration(t.Context(), evaluator, source); err == nil {
				t.Fatal("historical schema accepted host-local opt-in")
			}
		})
	}
}
