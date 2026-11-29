# Workbench 0.15.0

Workbench 0.15.0 lets a package derive its `exports` from its module files.
`PackagePolicy.exports` is still an explicit mapping, or it is now
`exports = new DerivedExports { … }`. The two forms are mutually exclusive per
package. The 0.15.0 Pkl contract matches the binary.

Every 0.14.0 and earlier declaration keeps its released meaning. Derived
exports are gated on a 0.15.0 *declaration*; the `commit` fix below applies to
every version. The 0.14.0 `Repository.pkl` and
`PackageScopeRepository.pkl` are frozen byte for byte as published, so a 0.14.0
declaration cannot name `DerivedExports`. A golden test projects an in-place
0.14 fixture with the current code and requires the exact bytes the released
0.14.0 code produced. It does this three times: for the 0.14.0 declaration, for
its 0.15.0 twin with the same explicit exports, and for a 0.15.0 twin that
derives every package's exports.

## Derived exports

```pkl
packages {
  ["@a/core"] {
    directory = "pkg/@a/core"
    exports = new DerivedExports {}
  }
  ["@phosphor/mvvm"] {
    directory = "pkg/@phosphor/mvvm"
    exports = new DerivedExports {
      extraExports { ["./ViewDOM/jsx-*"] = "./src/ViewDOM.ts" }
      exportExceptionReason = "the JSX runtime that jsxImportSource names"
    }
  }
}
```

**The rule.** `roots` defaults to `{ ["src"] = ""; ["testing/src"] = "testing" }`.
For each root, every module file under it is exported. The key is
`"./" + join(prefix, path without extension)` and the target is
`"./" + root + "/" + path`:

| File | Export |
| --- | --- |
| `src/Name.ts` | `"./Name": "./src/Name.ts"` |
| `src/a/B.ts` | `"./a/B": "./src/a/B.ts"` |
| `src/View.tsx` | `"./View": "./src/View.tsx"` |
| `src/TaskWindow.viewmodels.ts` | `"./TaskWindow.viewmodels": "./src/TaskWindow.viewmodels.ts"` |
| `testing/src/X.ts` | `"./testing/X": "./testing/src/X.ts"` |

- **Module files** are `.ts`, `.tsx` and `.mts`.
- **Excluded, and so private.** The list is closed:
  - declaration files (`*.d.ts`, `*.d.tsx`, `*.d.mts`) and test files
    (`*.test.*`, `*.spec.*`);
  - anything under a directory named `internal` (the public/implementation
    line of the no-public-barrels ADR), `__tests__`, or any dot-directory;
  - any file whose stem does not match
    `^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$`: PascalCase, then optional
    lowercase parts joined by `.` or `-`. That is the repository's existing
    shape rule (`Name`, `Name.viewmodels`, `Name-x`), and the dotted stem is
    kept whole in the key. `index.browser.ts` is such a non-conforming stem.

  Development-only suffixes that the shape rule admits, such as
  `.plays.tsx`, `.specimens.ts`, `.compose.tsx` or `.bench.ts`, become public.
  A variant that must stay private belongs under `internal/`.
- **Refused:**
  - a key collision, such as `B.ts` and `B.tsx`. `src/testing/X.ts` also maps
    to `./testing/X`, and it is refused only when `testing/src/X.ts` exists;
  - a module whose stem is exactly `index`, because a barrel violates the
    ADR. `Index.ts` is an ordinary module;
  - an exported module below a directory segment that is neither
    lowercase-kebab nor PascalCase. Silently excluding it would make the
    module disappear from the exports. Only a directory holding a module that
    would otherwise be exported is refused;
  - a derived set that exports no module, including empty `roots`. Node treats
    a package without `exports` as open to every subpath;
  - roots that nest.
- **Assign, don't amend.** Write `exports = new DerivedExports { … }`. Writing
  `exports { … }` amends the explicit mapping.
- **Exceptions.** `extraExports` adds explicit entries beside the derived ones.
  It exists for the `@phosphor/mvvm` JSX runtime. It is admitted only when the
  package also declares `exportExceptionReason: String(!isEmpty)`, and a
  reason without entries is refused too.
  - Each target must name an observed file. A pattern target must match at
    least one.
  - A key may not repeat a derived key.
  - The refusals cite the declared reason.
- **Observation** is the working tree minus gitignored files, the same as 0.14
  role observation. A new, untracked module is exported before anyone runs
  `git add`; an ignored one never is.
- **Rendering.** Keys are rendered sorted, as explicit exports already are, so
  the generated order is canonical. `setup --check` reports derived exports
  like any owned field: a new module shows up as a differing `package.json`.
- **Scope.** Derived exports are projected by an in-place Workbench only. A
  context Workbench refuses them, with the other in-place-only fields.

### Every refusal teaches the conforming move

A DerivedExports refusal, and a MissingExport into a package whose exports are
derived, states the rule in one line plus the remedy for its case, so no
package needs an exception:

| Case | Remedy |
| --- | --- |
| A module that should not be public | Move it under `internal/` |
| A non-conforming stem (`main.ts`, `Laws_EventLog.ts`) | Rename the file to `Name.ts`, `Name.viewmodels.ts` or `Name-x.ts` |
| A barrel | Delete `index.*` and import the modules directly |
| Testing helpers (flat `testing/X.ts`, `__tests__/`) | Put them under `testing/src/` |
| A test file | Test files are never exported; move what other packages need into a non-test module under `testing/src/` |
| A declaration file | It is never exported; if it is a module, rename it to `Name.ts` |
| A collision | Rename one of the files |

A MissingExport into a derived package names its case:
- the imported module lies under `internal/` or a dot-directory;
- its stem does not conform, so the remedy is the rename (the importer wants it
  public);
- it is a declaration file, or a test file;
- the specifier names the file rather than its key: `@a/x/src/Core`,
  `@a/x/testing/src/Kit` or `@a/x/Core.ts`. The message names the export to
  import instead;
- it lies under `__tests__/`, or outside the root its key prefix names;
- no module produces the subpath (a retired or misspelled path);
- the import names the package root `.`, which the rule never exports.

For example:

```text
pkg/@a/app/src/main.ts:1: package "@a/app" imports "@a/core/main": participating package "@a/core" has no matching exports declaration. Remedy: src/main.ts has the non-conforming stem "main"; to make it public, rename the file to Name.ts, Name.viewmodels.ts or Name-x.ts. Derived exports rule: each .ts, .tsx or .mts module is exported under src/ as ./<path> and under testing/src/ as ./testing/<path>, except declaration files (*.d.ts, *.d.tsx, *.d.mts), test files (*.test.*, *.spec.*) and anything under internal/, __tests__/ or a dot-directory; its stem must match ^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$ (PascalCase, then optional lowercase parts joined by . or -: Name, Name.viewmodels, Name-x), each directory between the root and the module is lowercase-kebab or PascalCase, and a module whose stem is exactly index is a refused barrel.
```

## In-place versions

- An InPlaceSubject amends the 0.14.0 or 0.15.0 contract. The InPlaceSubject
  schema itself is unchanged, and the published 0.14.0 bytes are pinned by a
  test.
- `workbench.pkl` (and its scopes) must amend the same version as the
  InPlaceSubject. A 0.14.0 Subject with a 0.15.0 declaration is refused, and
  so is the reverse.
- An in-place `commit` loads the commit plan of the InPlaceSubject's version.
- The published 0.15.0 `package://…/InPlaceSubject.pkl` URI can only be
  verified once it is published; release acceptance does that.

## Fixes from the 0.14 review

- `commit` propagates an error from detecting an in-place Workbench, such as
  an unreadable or malformed `workbench-subject.pkl`. It no longer falls
  through to context mode. `setup` still ignores that error, which is
  harmless: context mode then fails on the same Subject.

## Golden test scope

The 0.14 golden test is one hand-built in-place fixture written at tag
0.14.0. It covers a scope, bases, roles, a standalone project, a circular mark,
a pattern export, package fields and a null `private`. The breadth comes from
the monorepo gate.

## Monorepo gate

The gate ran at **workbench-go `8e2093b`** (`8e2093be3f95…`), the code under
release. Later commits change only documentation. It ran against **monorepo
origin/main `a446a8950c1`**, without Dagger, one `setup` at a time.

The harness is committed at
[`tools/monorepo-gate/`](../tools/monorepo-gate/README.md). It refuses a dirty
workbench-go tree, builds the binary itself, and records `git rev-parse HEAD`
and `go version -m`: `vcs.revision=8e2093be3f95…`, `vcs.modified=false`. The
reference is the released 0.14.0 binary, `workbench 0.14.0 (523fd2a…)`; its
archive sha256 was checked against the published checksum.

| Step | Result |
| --- | --- |
| R14: released 0.14.0 binary, 0.14 declaration (published URIs) | reference tree `18354b8d27…`; 903 owned files; `setup --check` fixed point |
| R15a: the 0.15 binary, the same 0.14 declaration | byte-identical; `--check` fixed point |
| R15b: the 0.15 binary, the 0.15 declaration with explicit exports | byte-identical; `--check` fixed point |
| Rule over all 233 packages | **110 conform**, **123 deviate**, **8 of them refused**. Each refusal is a derived set with no module: 5 packages without exports, plus 3 whose committed exports name modules the rule does not export (flat `testing/*.ts` in `@api/replicated-stores`, and lowercase stems in two `@infra/*-alchemy` packages). The conforming set equals the independent re-implementation's |
| R15c: the 110 conforming packages declared `exports = new DerivedExports {}` | byte-identical; `--check` fixed point |

**Step R15c is close to circular.** The conforming set is computed by the
same rule the binary applies, so R15c mainly shows that the declared form
renders what the rule computed. The independent evidence has two parts:
- **The TypeScript re-implementation** (`tools/monorepo-gate/independent-rule.mts`),
  written from the spec. It must produce the same conforming set.
- **The census arithmetic.** The census counted 106 conforming and 127
  deviating under the narrower top-level `src/*.ts` rule. Under the 0.15 rule,
  8 census-conforming packages deviate and 12 census-deviating packages
  conform: 127 − 12 + 8 = 123. The 8 are:
  - nested `src` (`@application-tests/api-server`);
  - `testing/src` (`@block-editor/composed-model`);
  - `.tsx` (`@dev/devstate-view-dom`);
  - underscore stems (`@phosphor/basindb-test`);
  - four packages with no module to export (`@application-tests/links-server`,
    `@application-tests/local-dev-server`, `@infra/local-llm-proxy-alchemy`,
    `@phosphor/basindb-examples`). These stay on explicit (empty) exports.

Install with `mise use github:phosphorco/workbench-go@0.15.0`. Release archives
include private pinned runtimes, licenses, checksums and attestations for
macOS/Linux on ARM64/x64, plus the `workbench@0.15.0` Pkl package.
