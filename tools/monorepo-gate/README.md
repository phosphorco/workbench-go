# Monorepo gate for contract 0.15.0 (derived exports)

This harness proves a Workbench build against a real monorepo commit, without
Dagger. It writes only to a scratch clone and to `<out-dir>`.

```sh
WORKBENCH14=<released 0.14.0 bin/workbench> \
WORKBENCH_GO=<clean workbench-go checkout at the commit under test> \
TYPESCRIPT_FROM=<directory resolving typescript 5.9.3> \
CENSUS=<optional census rule-deviations.json> \
  tools/monorepo-gate/run-gate.sh <monorepo clone> <full monorepo commit sha> <out-dir>
```

| File | Role |
| --- | --- |
| `run-gate.sh` | The gate. It refuses a dirty `WORKBENCH_GO` and builds the 0.15 binary from it. It records `git rev-parse HEAD` and `go version -m` and requires `vcs.revision` to equal HEAD and `vcs.modified=false`. It then runs the steps below and exits non-zero on any failure |
| `derive-declaration.mts` | Derives the in-place declaration from the monorepo's committed manifests and tsconfigs: bases, roles, projects, root fields, package fields and circular edges. `CONTRACT_BASE` selects the 0.14.0 or 0.15.0 contract. `DERIVED_EXPORTS_FOR` names the packages declared with `exports = new DerivedExports {}` |
| `derived-report.mts` | Compares each package's committed exports with the Go rule's derivation (`TestDerivedExportsDump`). It writes `conforming.txt`, `deviating.json` and `DERIVED-REPORT.md`, optionally cross-checked against the census |
| `independent-rule.mts` | Re-implements the rule from the spec, not from the Go code. The gate requires its conforming set to equal the Go rule's |

## Steps

Each step compares the projected tree, meaning every file except the declaration inputs, with the tree from the released 0.14.0 binary. After every `setup`, `setup --check` must exit 0.

1. **R14:** the released 0.14.0 binary with the 0.14 declaration at the published URIs. Its tree is the reference.
2. **R15a:** the 0.15 binary with the same 0.14 declaration. The tree must be byte-identical to the reference.
3. **R15b:** the 0.15 binary with the 0.15 declaration and explicit exports. The tree must be byte-identical.
4. **Dump and compare:** dump the Go rule's derived exports for every package, and require its conforming set to equal the independent re-implementation's.
5. **R15c:** every conforming package switched to `DerivedExports`. The tree must be byte-identical.

**Step 5 is close to circular.** The conforming set is computed by the same rule the binary applies, so step 5 mainly shows that the declared form renders what the dump computed. The independent evidence has two parts:
- the TypeScript re-implementation, which must agree on the conforming set (step 4);
- the census arithmetic in `DERIVED-REPORT.md`, which compares the result against the census's narrower top-level `src/*.ts` rule.

Each `setup` takes about 20 s, and the steps run one at a time.
