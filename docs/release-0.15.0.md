# Workbench 0.15.0

Workbench 0.15.0 lets a package derive its `exports` from its module files.
`PackagePolicy.exports` is still an explicit mapping, or it is now
`exports = new DerivedExports { … }`. The two forms are mutually exclusive per
package. The 0.15.0 Pkl contract matches the binary.

Every 0.14.0 and earlier declaration keeps its released meaning. Every behavior
below is gated on a 0.15.0 *declaration*. The 0.14.0 `Repository.pkl` and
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
- **Excluded, and so private:**
  - declaration files (`*.d.ts`, `*.d.mts`) and test files (`*.test.*`,
    `*.spec.*`);
  - anything under a directory named `internal` (the public/implementation
    line of the no-public-barrels ADR), `__tests__`, or any dot-directory;
  - any file whose stem does not match
    `^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$`. That is the repository's existing
    shape rule (`Name`, `Name.viewmodels`, `Name-x`), and the dotted stem is
    kept whole in the key.
- **Refused:**
  - a key collision, such as `B.ts` and `B.tsx`, or `src/testing/X.ts` and
    `testing/src/X.ts`;
  - an `index.*` module, because a barrel violates the ADR;
  - an exported module below a directory segment that is neither
    lowercase-kebab nor PascalCase. Silently excluding it would make the
    module disappear from the exports;
  - roots that nest.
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
| Testing helpers (flat `testing/X.ts`, `__tests__/`, test files) | Put them under `testing/src/` |
| A collision | Rename one of the files |

A MissingExport into a derived package names its case:
- the imported module lies under `internal/` or a dot-directory;
- its stem does not conform;
- it is a test or declaration file;
- it lies under `__tests__/`, or outside the root its key prefix names;
- no module produces the subpath (a retired or misspelled path);
- the import names the package root `.`, which the rule never exports.

For example:

```text
pkg/@a/app/src/main.ts:1: package "@a/app" imports "@a/core/main": participating package "@a/core" has no matching exports declaration. Remedy: src/main.ts has the non-conforming stem "main"; rename the file to Name.ts, Name.viewmodels.ts or Name-x.ts, or move a module that should not be public under internal/. Derived exports rule: each .ts, .tsx or .mts module is exported under src/ as ./<path> and under testing/src/ as ./testing/<path>, except *.d.ts, *.test.* and *.spec.* files and anything under internal/, __tests__/ or a dot-directory; a stem is Name, Name.viewmodels or Name-x, each directory is lowercase-kebab or PascalCase, and index.* is refused.
```

## In-place versions

- An InPlaceSubject amends the 0.14.0 or 0.15.0 contract. The InPlaceSubject
  schema itself is unchanged, and the published 0.14.0 bytes are pinned by a
  test.
- `workbench.pkl` (and its scopes) must amend the same version as the
  InPlaceSubject. A 0.14.0 Subject with a 0.15.0 declaration is refused, and
  so is the reverse.
- An in-place `commit` loads the commit plan of the InPlaceSubject's version.

## Fixes from the 0.14 review

- `commit` propagates an error from detecting an in-place Workbench, such as
  an unreadable or malformed `workbench-subject.pkl`. It no longer falls
  through to context mode.

## Monorepo gate

The gate runs at monorepo origin/main without Dagger, under the shared-engine
limits. The harness is in the 0.15 PR notes.

1. With every package still declaring its explicit exports, the projection is
   byte-identical to the released 0.14.0 binary's. This holds for the 0.14.0
   declaration and for its 0.15.0 twin.
2. Every package that the 0.15 rule computes as conforming is switched to
   `DerivedExports`, and the projection is still byte-identical.
3. Every other package is reported with its derived-minus-committed and
   committed-minus-derived sets. The census split (106 conforming, 127
   deviating, under the narrower top-level `src/*.ts` rule) is a cross-check.

Install with `mise use github:phosphorco/workbench-go@0.15.0`. Release archives
include private pinned runtimes, licenses, checksums and attestations for
macOS/Linux on ARM64/x64, plus the `workbench@0.15.0` Pkl package.
