package acceptance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/phosphorco/workbench-go/internal/distribution"
)

// The fake release API proves Mise's native asset autodetection and archive
// layout without publication. The checked workflow marker below keeps the real
// anonymous GitHub release + clean runner setup boundary explicit for final proof.
func TestDistributionV1ArchiveAndMiseCandidateNamesPublicBoundary(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Workbench V1 distribution does not target this development host")
	}
	mise, err := exec.LookPath("mise")
	if err != nil {
		t.Skip("Mise is unavailable; final public acceptance remains mandatory")
	}
	root := t.TempDir()
	inputs := distributionV1Inputs(t, root)
	platform := distribution.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	assetName, err := distribution.AssetName("0.5.0", platform)
	if err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, "first", assetName)
	second := filepath.Join(root, "second", assetName)
	if err := distribution.WriteArchive(first, inputs); err != nil {
		t.Fatal(err)
	}
	if err := distribution.WriteArchive(second, inputs); err != nil {
		t.Fatal(err)
	}
	firstBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatal("identical release inputs did not produce a deterministic archive")
	}
	digest := sha256.Sum256(firstBytes)
	checksum := []byte(hex.EncodeToString(digest[:]) + "\n")

	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		assets := []map[string]any{}
		for _, name := range []string{
			"workbench-0.5.0-linux-arm64.tar.gz", "workbench-0.5.0-linux-x64.tar.gz",
			"workbench-0.5.0-macos-arm64.tar.gz", "workbench-0.5.0-macos-x64.tar.gz",
		} {
			assets = append(assets,
				map[string]any{"name": name, "browser_download_url": server.URL + "/assets/" + name, "url": server.URL + "/api/assets/" + name},
				map[string]any{"name": name + ".sha256", "browser_download_url": server.URL + "/assets/" + name + ".sha256", "url": server.URL + "/api/assets/" + name + ".sha256"},
			)
		}
		release := map[string]any{"tag_name": "0.5.0", "created_at": "2026-08-25T00:00:00Z", "draft": false, "prerelease": false, "assets": assets}
		switch request.URL.Path {
		case "/repos/phosphorco/workbench-go/releases":
			response.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(response).Encode([]any{release})
		case "/repos/phosphorco/workbench-go/releases/tags/0.5.0":
			response.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(response).Encode(release)
		case "/assets/" + assetName, "/api/assets/" + assetName:
			_, _ = response.Write(firstBytes)
		case "/assets/" + assetName + ".sha256", "/api/assets/" + assetName + ".sha256":
			_, _ = response.Write(checksum)
		default:
			http.NotFound(response, request)
		}
	})
	server.Start()
	t.Cleanup(server.Close)

	data := filepath.Join(root, "mise-data")
	identity := fmt.Sprintf("github:phosphorco/workbench-go[api_url=%s,github_attestations=false]@0.5.0", server.URL)
	command := exec.Command(mise, "install", identity)
	command.Dir = root
	command.Env = append(os.Environ(),
		"HOME="+filepath.Join(root, "home"), "MISE_DATA_DIR="+data,
		"MISE_CACHE_DIR="+filepath.Join(root, "mise-cache"), "MISE_STATE_DIR="+filepath.Join(root, "mise-state"),
		"MISE_CONFIG_DIR="+filepath.Join(root, "mise-config"), "MISE_GITHUB_GH_CLI_TOKENS=false", "MISE_GITHUB_USE_GIT_CREDENTIALS=false",
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Mise local-candidate install: %v\n%s", err, output)
	}
	installed := filepath.Join(data, "installs", "github-phosphorco-workbench-go", "0.5.0")
	for _, path := range []string{"bin/workbench", "libexec/workbench/pkl", "libexec/workbench/bun"} {
		if _, err := os.Stat(filepath.Join(installed, filepath.FromSlash(path))); err != nil {
			t.Fatalf("Mise installation lacks %s: %v", path, err)
		}
	}

	workflow := readFile(t, filepath.Join("..", ".github", "workflows", "release-acceptance.yml"))
	for _, marker := range []string{
		"mise install github:phosphorco/workbench-go@0.9.1",
		"workbench skills check",
		"workbench buildable resolve --name cold --platform linux-x86_64 --format json",
		`"digest":"[0-9a-f]{64}"`,
		"releases/download/0.9.0/workbench@0.9.0#/Repository.pkl",
		`root = ".local-build/cold"`, `root = ".ci-build/cold"`,
		`test ! -e "$MISE_DATA_DIR/installs"`, "published Workbench cold resolver=",
		"GH_TOKEN: \"\"", "GITHUB_TOKEN: \"\"",
		"Verify and check freshness of an origin-shaped legacy manifest",
		"workbench buildable attest --name basindb-state-sql-browser --candidate-root .local-build/basindb-state-sql-browser",
		"workbench buildable check-fresh --name basindb-state-sql-browser --candidate-root .local-build/basindb-state-sql-browser --built-from HEAD --against origin/main",
		"origin-shaped fixture origin/main=", "origin-shaped legacy manifest verify exit=",
		"origin-shaped legacy manifest check-fresh exit=", "origin-shaped legacy manifest keys=",
		"origin-shaped legacy manifest source facts=synthetic fixture", "origin/main observed output identities=",
		"basindb_sql_browser.js", "basindb_sql_browser_bg.wasm", "basindb_sql_browser.d.ts",
		"Consume a candidate sealed by published 0.6.1 with published 0.9.1",
		"published_revision:", "required: true", "fixture_revision:", "default: published-0.9.1", "EXPECTED_PUBLISHED_REVISION: ${{ inputs.published_revision }}", "FIXTURE_REVISION: ${{ inputs.fixture_revision }}", "ACCEPTANCE_REVISION=\"$FIXTURE_REVISION\"", "published binary provenance does not match expected published revision", "github:phosphorco/workbench-go@0.6.1",
		"releases/download/0.6.0/workbench@0.6.0#/Repository.pkl",
		"published 0.6.1 legacy manifest declarationIdentity=absent",
		"published 0.6.1 sealed output evidence=sha256", "published 0.9.1 consuming verify exit=",
		"published 0.9.1 consuming check-fresh exit=", "buildable materialize --name compat --platform linux-x86_64 --destination materialized",
		"bash acceptance/release_compatibility.sh",
		"command/scenario                  0.6.1 exit  0.9.1 exit", "python3 - \"$manifest\"",
	} {
		if !strings.Contains(workflow, marker) {
			t.Errorf("final public acceptance workflow lacks marker %q", marker)
		}
	}
	if strings.Contains(workflow, "git clone --depth 1 --branch main https://github.com/phosphorco/monorepo.git") {
		t.Fatal("release acceptance must not clone the private monorepo; use the public 0.6.1 seal/0.9.1 consume witness")
	}
	for _, forbidden := range []string{"workbench setup", "0.4.0/workbench@0.4.0", "workbench/proof-0.4.0"} {
		if strings.Contains(workflow, forbidden) {
			t.Errorf("release acceptance silently treats invalid historical skill bytes as a setup success through %q", forbidden)
		}
	}
	for _, forbidden := range []string{
		"EXPECTED_PUBLISHED_REVISION: ${{ inputs.revision || github.sha }}",
		"EXPECTED_PUBLISHED_REVISION: ${{ inputs.revision }}",
		"ACCEPTANCE_REVISION=\"$EXPECTED_PUBLISHED_REVISION\"",
	} {
		if strings.Contains(workflow, forbidden) {
			t.Fatalf("release acceptance conflates published binary provenance with fixture source revision through %q", forbidden)
		}
	}
}

func TestReleaseAcceptanceSelectsPublishedCoordinatesAndObservedBinding(t *testing.T) {
	workflow := readFile(t, filepath.Join("..", ".github", "workflows", "release-acceptance.yml"))
	for _, marker := range []string{
		"published_version:", "contract_version:", "default: 0.9.1", "default: 0.9.0",
		"PUBLISHED_VERSION: ${{ inputs.published_version }}", "CONTRACT_VERSION: ${{ inputs.contract_version }}",
		"0.9.1/0.9.0|0.10.0/0.10.0|0.11.0/0.11.0|0.12.0/0.12.0|0.12.1/0.12.0|0.12.2/0.12.0|0.13.0/0.13.0|0.14.0/0.14.0|0.15.0/0.15.0", "unsupported published binary and contract pair",
		"EXPECTED_PUBLISHED_REVISION: ${{ inputs.published_revision }}",
		"if: (inputs.published_version == '0.10.0' || inputs.published_version == '0.11.0') && matrix.runner == 'ubuntu-24.04'",
		"releases/download/${{ inputs.contract_version }}/workbench@${{ inputs.contract_version }}#/Repository.pkl",
		`buildInputBinding = "observed-v1"`, "buildable build --name hello", "buildable seal --name hello",
		"buildable resolve --name hello", `"$binary" run hello --`, "different producer inputs",
		"build A / seal B was accepted", "run accepted changed producer inputs",
		"Exercise the published host-local build binding",
		"if: (inputs.contract_version == '0.12.0' || inputs.contract_version == '0.13.0' || inputs.contract_version == '0.14.0' || inputs.contract_version == '0.15.0') && matrix.runner == 'ubuntu-24.04'",
		"releases/download/0.12.0/workbench@0.12.0#/Repository.pkl",
		`localExecution = "host-observed-v1"`, "full seal accepted missing foreign-platform output",
		"host-local run accepted changed producer inputs",
	} {
		if !strings.Contains(workflow, marker) {
			t.Errorf("release acceptance lacks %q", marker)
		}
	}
}

func TestReleaseWorkflowBuildsCompleteCandidateBeforeTagOnlyPublication(t *testing.T) {
	workflow := readFile(t, filepath.Join("..", ".github", "workflows", "release.yml"))
	for _, marker := range []string{
		`tags: ["0.15.0"]`,
		"workflow_dispatch:",
		"release/acquire-pkl.sh",
		`case "$PKL_EXECUTABLE" in /*)`,
		"published_revision: ${{ github.sha }}",
		`published_version: "0.15.0"`, `contract_version: "0.15.0"`,
		"if: github.event_name == 'push' && github.ref_type == 'tag'",
		"needs: [binaries, contracts]",
		"candidate-checks:",
		"needs: [binaries, contracts, candidate-checks]",
		"Prove installed context activation, no-source behavior, and cleanup",
		`daemon_pids=$(lsof -t "$socket" | sort -u)`,
		"subject-path: candidate/out/workbench-*.tar.gz",
		"subject-path: contracts/workbench@0.15.0.zip",
		"gh release create",
	} {
		if !strings.Contains(workflow, marker) {
			t.Errorf("release workflow lacks marker %q", marker)
		}
	}
	if got := strings.Count(workflow, "if: github.event_name == 'push' && github.ref_type == 'tag'"); got != 2 {
		t.Errorf("tag-only publication gates = %d, want release and public acceptance", got)
	}
	if got := strings.Count(workflow, "- runner:"); got != 4 {
		t.Errorf("native binary matrix entries = %d, want four", got)
	}
	if got := strings.Count(workflow, "uses: actions/attest@"); got != 2 {
		t.Errorf("attestation steps = %d, want one four-platform step plus one contract step", got)
	}

	platforms := []distribution.Platform{
		{OS: "darwin", Arch: "arm64"},
		{OS: "darwin", Arch: "amd64"},
		{OS: "linux", Arch: "arm64"},
		{OS: "linux", Arch: "amd64"},
	}
	assets := map[string]struct{}{
		"workbench@0.5.0":            {},
		"workbench@0.5.0.sha256":     {},
		"workbench@0.5.0.zip":        {},
		"workbench@0.5.0.zip.sha256": {},
	}
	for _, platform := range platforms {
		name, err := distribution.AssetName("0.5.0", platform)
		if err != nil {
			t.Fatal(err)
		}
		assets[name] = struct{}{}
		assets[name+".sha256"] = struct{}{}
	}
	if len(assets) != 12 {
		t.Fatalf("release asset set = %d, want 12", len(assets))
	}
	if attestations := len(platforms) + 1; attestations != 5 {
		t.Fatalf("release attestation subjects = %d, want 5", attestations)
	}
}

func TestPublishedCompatibilityMatrixOwnsIndependentOldAndNewExitChecks(t *testing.T) {
	path := filepath.Join("..", "acceptance", "release_compatibility.sh")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("published compatibility matrix %s is not executable", path)
	}
	script := readFile(t, path)
	for _, marker := range []string{
		"mise install \"github:phosphorco/workbench-go@$version\"",
		"amends \"package://github.com/phosphorco/workbench-go/releases/download/0.6.0/workbench@0.6.0#/Repository.pkl\"",
		"command/scenario                  0.6.1 exit  0.9.1 exit",
		"buildable build --name compat --platform linux-x86_64",
		"buildable seal --name compat --candidate-root .local-build/compat",
		`buildable "$attestation_operation" --name compat --candidate-root .local-build/compat`,
		"buildable check-fresh --name compat --candidate-root .local-build/compat --built-from HEAD --against origin/main",
		"buildable materialize --name compat --platform linux-x86_64 --destination materialized",
		"test \"$old_status\" -eq 1",
		"test \"$new_status\" -eq 1",
		`grep -Eq '"digest":"[0-9a-f]{64}"'`,
		`grep -Fq '"sha256"'`,
	} {
		if !strings.Contains(script, marker) {
			t.Errorf("published compatibility matrix lacks marker %q", marker)
		}
	}
}

func distributionV1Inputs(t *testing.T, root string) distribution.ArchiveInputs {
	t.Helper()
	file := func(name, contents string, executable bool) string {
		path := filepath.Join(root, "inputs", name)
		writeFile(t, path, contents)
		if executable {
			if err := os.Chmod(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		return path
	}
	return distribution.ArchiveInputs{
		Version: "0.5.0", Revision: snapshotPruneV1Commit,
		WorkbenchBinary: file("workbench", "#!/bin/sh\necho workbench\n", true),
		PklBinary:       file("pkl", "#!/bin/sh\necho pkl\n", true), BunBinary: file("bun", "#!/bin/sh\necho bun\n", true),
		RuntimeLock: file("runtime-lock.json", "{}\n", false), WorkbenchLicense: file("workbench-license", "license\n", false),
		PklLicense: file("pkl-license", "license\n", false), PklNotice: file("pkl-notice", "notice\n", false),
		PklThirdPartyNotice: file("pkl-third-party", "third party\n", false), BunLicense: file("bun-license", "license\n", false),
		GoLicense: file("go-license", "license\n", false), GoPatents: file("go-patents", "patents\n", false),
		PklGoLicense: file("pkl-go-license", "license\n", false), PklGoNotice: file("pkl-go-notice", "notice\n", false),
		DoublestarLicense: file("doublestar-license", "license\n", false),
		MsgpackLicense:    file("msgpack-license", "license\n", false), TagparserLicense: file("tagparser-license", "license\n", false),
		ShLicense: file("sh-license", "license\n", false), TomlLicense: file("toml-license", "license\n", false),
		YAMLLicense: file("yaml-license", "license\n", false),
	}
}
