#!/usr/bin/env bun
// Derives a contract 0.14 (or, with CONTRACT_BASE, 0.15) in-place declaration from the committed files of a
// monorepo checkout (the stand-in for the eventual workspaces-sync bridge):
// bases, roles, consumes, overlaps, foreign files, standalone projects, root
// fields and package fields, plus the circular-edge file from the committed
// "circular": true marks. Writes only into <out-dir>. Everything the
// declaration cannot carry is listed in <out-dir>/gaps.json.
//
// usage: TYPESCRIPT_FROM=<dir resolving typescript> bun derive-declaration.mts <repo-root> <out-dir>
import { mkdirSync, readFileSync, writeFileSync, existsSync } from "node:fs"
import { createRequire } from "node:module"
import { join, posix } from "node:path"

type Json = null | boolean | number | string | Json[] | { [key: string]: Json }
const [root, outDir] = process.argv.slice(2)
// CONTRACT_BASE selects the contract: the local candidate by default, or a
// published package, e.g. package://github.com/phosphorco/workbench-go/releases/download/0.14.0/workbench@0.14.0#/
const contractBase = process.env.CONTRACT_BASE ?? "workbench-contract:/0.14.0/"
// 0.15: packages (one name per line in DERIVED_EXPORTS_FOR) declared with
// exports = new DerivedExports {} instead of their committed mapping.
const derivedFor = new Set(process.env.DERIVED_EXPORTS_FOR ? readFileSync(process.env.DERIVED_EXPORTS_FOR, "utf8").split("\n").filter(Boolean) : [])
if (!root || !outDir) throw new Error("usage: derive-declaration-v014.mts <repo-root> <out-dir>")
const ts = createRequire(join(process.env.TYPESCRIPT_FROM ?? root, "package.json"))("typescript") as typeof import("typescript")

const tracked = (await Bun.$`git -C ${root} ls-files`.text()).split("\n").filter(Boolean)
const trackedSet = new Set(tracked)
const readJson = (file: string) => JSON.parse(readFileSync(join(root, file), "utf8")) as { [key: string]: Json }
const rootManifest = readJson("package.json")
const globs = (rootManifest.workspaces as string[]).map((g) => new Bun.Glob(`${g}/package.json`))
const manifests = tracked.filter((f) => globs.some((g) => g.match(f)) && !f.split("/").includes("node_modules")).sort()

const gaps: Array<{ path: string; kind: string; detail: string }> = []
const gap = (path: string, kind: string, detail: string) => gaps.push({ path, kind, detail })

// ---- Pkl rendering ----------------------------------------------------------
const pklString = (value: string) => JSON.stringify(value).replaceAll("\\(", "\\\\(")
const pklValue = (value: Json, indent: string): string => {
  if (value === null) return "null"
  if (typeof value === "string") return pklString(value)
  if (typeof value === "number" || typeof value === "boolean") return JSON.stringify(value)
  const inner = indent + "  "
  if (Array.isArray(value)) {
    if (value.length === 0) return "new Listing {}"
    return `new Listing {\n${value.map((item) => `${inner}${pklValue(item, inner)}`).join("\n")}\n${indent}}`
  }
  const entries = Object.entries(value)
  if (entries.length === 0) return "new Mapping {}"
  return `new Mapping {\n${entries.map(([k, v]) => `${inner}[${pklString(k)}] = ${pklValue(v, inner)}`).join("\n")}\n${indent}}`
}
const pklMappingBody = (value: { [key: string]: Json }, indent: string) =>
  Object.entries(value).map(([k, v]) => `${indent}[${pklString(k)}] = ${pklValue(v, indent)}`).join("\n")
const pklListing = (values: readonly string[]) => `new Listing { ${values.map(pklString).join("; ")} }`

// ---- bases ------------------------------------------------------------------
const owned = new Set(["composite", "outDir", "tsBuildInfoFile"])
const baseFiles = tracked.filter((f) => posix.basename(f) === "tsconfig.base.json" && !f.includes("__fixtures__") && !f.includes("/node_modules/"))
type Base = { name: string; directory: string; file: string }
const bases: Base[] = baseFiles.map((file) => {
  const directory = posix.dirname(file)
  return { name: directory === "." ? "root" : directory.replace(/^pkg\/@/, "").replaceAll("/", "-"), directory, file }
})
const nearestBase = (directory: string) =>
  bases
    .filter((b) => b.directory === "." || directory === b.directory || directory.startsWith(b.directory + "/"))
    .sort((a, b) => (b.directory === "." ? 0 : b.directory.length) - (a.directory === "." ? 0 : a.directory.length))[0]
const renderBase = (base: Base) => {
  const raw = readJson(base.file)
  const lines = [`    [${pklString(base.name)}] {`, `      directory = ${pklString(base.directory)}`]
  for (const key of Object.keys(raw)) {
    if (!["//", "$schema", "extends", "typeAcquisition", "compilerOptions", "include", "exclude"].includes(key)) gap(base.file, "base-key", key)
  }
  if (raw.extends !== undefined) gap(base.file, "base-extends", String(raw.extends))
  if (raw.$schema !== undefined) lines.push(`      \`$schema\` = ${pklString(String(raw.$schema))}`)
  if (raw.typeAcquisition !== undefined) lines.push(`      typeAcquisition = ${pklValue(raw.typeAcquisition, "      ")}`)
  const options = { ...(raw.compilerOptions as { [key: string]: Json }) }
  for (const key of Object.keys(options)) if (owned.has(key)) {
    if (key === "composite" && options[key] !== true) gap(base.file, "owned-value", `${key}=${JSON.stringify(options[key])}`)
    if (key === "outDir" && options[key] !== "${configDir}/dist-types") gap(base.file, "owned-value", `${key}=${JSON.stringify(options[key])}`)
    delete options[key]
  }
  lines.push(`      compilerOptions {\n${pklMappingBody(options, "        ")}\n      }`)
  for (const key of ["include", "exclude"]) if (raw[key] !== undefined) lines.push(`      ${key} = ${pklValue(raw[key], "      ")}`)
  lines.push("    }")
  return lines.join("\n")
}

// ---- packages ---------------------------------------------------------------
type Pkg = { name: string; dir: string; manifest: { [key: string]: Json } }
const packages: Pkg[] = manifests.map((m) => ({ name: String(readJson(m).name), dir: posix.dirname(m), manifest: readJson(m) }))
const byDir = new Map(packages.map((p) => [p.dir, p]))
const owningPackage = (file: string) =>
  packages.filter((p) => file.startsWith(p.dir + "/")).sort((a, b) => b.dir.length - a.dir.length)[0]

const fileNames = (config: string): Set<string> => {
  const parsed = ts.getParsedCommandLineOfConfigFile(join(root, config), {}, { ...ts.sys, onUnRecoverableConfigFileDiagnostic: () => {} })
  return new Set((parsed?.fileNames ?? []).map((f) => posix.relative(root, f)).filter((f) => trackedSet.has(f)))
}

const circular: string[] = []
const dependencyClasses = ["dependencies", "devDependencies", "peerDependencies", "optionalDependencies"] as const
const ownedFields = new Set(["//", "name", "private", "type", "imports", "exports", ...dependencyClasses])

const renderRole = (pkg: Pkg | undefined, config: string, role: string, standalone: boolean, overlaps: string[]) => {
  const raw = readJson(config)
  const directory = posix.dirname(config)
  const lines: string[] = []
  for (const key of Object.keys(raw)) {
    if (!["//", "extends", "compilerOptions", "include", "exclude", "files", "references"].includes(key)) gap(config, "role-key", key)
  }
  if (raw.extends === undefined) lines.push("extendsBase = false")
  else {
    const target = posix.normalize(posix.join(directory, String(raw.extends)))
    const nearest = nearestBase(directory)
    const named = bases.find((b) => b.file === target)
    if (!named) gap(config, "extends-not-a-base", String(raw.extends))
    else if (nearest?.file !== target) lines.push(`base = ${pklString(named.name)}`)
  }
  for (const key of ["include", "exclude", "files"]) if (raw[key] !== undefined) lines.push(`${key} = ${pklValue(raw[key], "")}`)
  const foreign: Record<string, string> = {}
  for (const file of (raw.files ?? []) as string[]) {
    if (!file.startsWith("../")) continue
    const resolved = posix.normalize(posix.join(directory, file))
    const owner = owningPackage(resolved)
    if (!owner) gap(config, "foreign-file-without-package", file)
    else foreign[file] = owner.name
  }
  if (Object.keys(foreign).length > 0) lines.push(`foreignFiles {\n${pklMappingBody(foreign, "  ")}\n}`)
  if (overlaps.length > 0) lines.push(`alsoIncludes = ${pklListing(overlaps)}`)
  if (role !== "sources") lines.push("development = true")
  const options = { ...((raw.compilerOptions ?? {}) as { [key: string]: Json }) }
  for (const key of Object.keys(options)) if (owned.has(key) || key === "rootDir") {
    const expected = role === "sources" ? "${configDir}/dist-types" : `\${configDir}/dist-types/${role}`
    if (key !== "outDir" || options[key] !== expected) gap(config, "owned-in-role", `${key}=${JSON.stringify(options[key])}`)
    delete options[key]
  }
  if (Object.keys(options).length > 0) lines.push(`compilerOptions {\n${pklMappingBody(options, "  ")}\n}`)
  const consumes: string[] = []
  const references: string[] = []
  for (const reference of (raw.references ?? []) as Array<{ path: string; circular?: boolean }>) {
    const target = posix.normalize(posix.join(directory, reference.path))
    const targetDir = posix.dirname(target)
    const targetRole = posix.basename(target).replace(/^tsconfig\./, "").replace(/\.json$/, "")
    if (pkg && targetDir === pkg.dir) { consumes.push(targetRole); continue }
    const targetPkg = byDir.get(targetDir)
    if (!targetPkg) { gap(config, "reference-outside-packages", reference.path); continue }
    if (reference.circular) {
      if (role !== "sources" || targetRole !== "sources") gap(config, "circular-not-sources", reference.path)
      circular.push(`${pkg?.name} -> ${targetPkg.name}`)
    }
    if (targetRole !== "sources" && role === "sources" && !standalone) gap(config, "derived-reference-to-non-sources-role", reference.path)
    references.push(targetRole === "sources" ? targetPkg.name : `${targetPkg.name}#${targetRole}`)
  }
  if (consumes.length > 0) lines.push(`consumes = ${pklListing(consumes.sort())}`)
  const derives = role === "sources" && !standalone
  if (!derives) {
    if (standalone) lines.push("deriveReferences = false")
    if (references.length > 0) lines.push(`references = ${pklListing([...new Set(references)].sort())}`)
  }
  return lines
}

const indentLines = (lines: string[], indent: string) => lines.flatMap((l) => l.split("\n")).map((l) => indent + l).join("\n")

const packageBlocks: string[] = []
for (const pkg of packages) {
  const m = pkg.manifest
  if (m.type !== "module") gap(pkg.dir, "type", JSON.stringify(m.type))
  const lines = [`directory = ${pklString(pkg.dir)}`, `dependencyVersions = "verbatim"`]
  if (m.private === undefined) lines.push("`private` = null")
  else if (m.private === false) lines.push("`private` = false")
  const seen = new Map<string, string>()
  for (const cls of dependencyClasses) {
    const kept: Record<string, string> = {}
    for (const [name, version] of Object.entries((m[cls] ?? {}) as Record<string, string>)) {
      const earlier = seen.get(name)
      if (earlier !== undefined && !((earlier === "devDependencies" && cls === "peerDependencies") || (earlier === "peerDependencies" && cls === "devDependencies"))) {
        gap(pkg.dir, "dropped-multi-class-duplicate", `${name}: ${earlier} kept, ${cls} dropped`)
        continue
      }
      if (earlier === undefined) seen.set(name, cls)
      kept[name] = version
    }
    if (Object.keys(kept).length > 0) lines.push(`${cls} {\n${pklMappingBody(kept, "  ")}\n}`)
  }
  for (const field of ["imports", "exports"]) {
    const value = m[field]
    if (field === "exports" && derivedFor.has(m.name as string)) { lines.push("exports = new DerivedExports {}"); continue }
    if (value === undefined) continue
    if (typeof value !== "object" || Array.isArray(value) || Object.values(value!).some((v) => typeof v !== "string")) {
      gap(pkg.dir, `${field}-shape`, JSON.stringify(value)); continue
    }
    lines.push(`${field} {\n${pklMappingBody(value as Record<string, string>, "  ")}\n}`)
  }
  const fields: Record<string, Json> = {}
  for (const [key, value] of Object.entries(m)) if (!ownedFields.has(key)) fields[key] = value
  if (Object.keys(fields).length > 0) lines.push(`fields {\n${pklMappingBody(fields, "  ")}\n}`)
  const roleConfigs = tracked.filter((f) => posix.dirname(f) === pkg.dir && /^tsconfig\.[a-z0-9]+\.json$/.test(posix.basename(f)) && posix.basename(f) !== "tsconfig.base.json")
  const roleNames = roleConfigs.map((f) => posix.basename(f).split(".")[1]!)
  const files = new Map(roleConfigs.map((f, i) => [roleNames[i]!, fileNames(f)]))
  const roleLines: string[] = []
  for (const [i, config] of roleConfigs.entries()) {
    const role = roleNames[i]!
    const mine = files.get(role)!
    const overlaps = roleNames.filter((other) => other !== role && other === "sources" && [...mine].some((f) => files.get(other)!.has(f)))
    for (const other of roleNames) {
      if (other === role || other === "sources" || role === "sources") continue
      if ([...mine].some((f) => files.get(other)!.has(f))) gap(config, "overlap-between-secondary-roles", other)
    }
    roleLines.push(`[${pklString(role)}] {\n${indentLines(renderRole(pkg, config, role, false, overlaps), "  ")}\n}`)
  }
  if (!trackedSet.has(`${pkg.dir}/tsconfig.json`)) gap(pkg.dir, "no-aggregator", "")
  if (roleConfigs.length === 0) gap(pkg.dir, "no-roles", "")
  lines.push(`roles {\n${indentLines(roleLines, "  ")}\n}`)
  packageBlocks.push(`  [${pklString(pkg.name)}] {\n${indentLines(lines, "    ")}\n  }`)
}

// ---- standalone projects ----------------------------------------------------
const projectFiles = tracked.filter((f) => {
  const base = posix.basename(f)
  if (!/^tsconfig(\.[a-z0-9-]+)?\.json$/.test(base) || base === "tsconfig.base.json" || f.includes("__fixtures__") || f.includes("/fixtures/") || f.includes("node_modules")) return false
  if (f === "tsconfig.json" || f.includes("/.tsconfigs/")) return false
  if (byDir.has(posix.dirname(f))) return false
  if (/^tsconfig\.(sources|test|e2e)\.json$/.test(base)) {
    gap(f, "stray-generated-role-file", "a role file outside every placed package; left unowned")
    return false
  }
  if (bases.some((b) => posix.dirname(f) === b.directory && base === "tsconfig.json")) return false
  const raw = readJson(f)
  return typeof raw["//"] === "string" && String(raw["//"]).startsWith("Generated from")
})
const projectBlocks = projectFiles.map((config) => `    [${pklString(config)}] {\n${indentLines(renderRole(undefined, config, config, true, []), "      ")}\n    }`)

// ---- root -------------------------------------------------------------------
const rootFields: Record<string, Json> = {}
for (const [key, value] of Object.entries(rootManifest)) if (key !== "//") rootFields[key] = value

const scopesNote = "single root declaration; every package is placed with directory"
const pkl = [
  `amends "${contractBase}Repository.pkl"`,
  ``,
  `// Derived by derive-declaration.mts from the committed manifests (${scopesNote}).`,
  `generatedMarker = "Generated by workbench from workbench.pkl"`,
  `circularEdges = new CircularEdgeSet { path = ".workbench/circular-edges.json" }`,
  `root = new RootManifest {`,
  `  packageJson {`,
  `    fields {`,
  pklMappingBody(rootFields, "      "),
  `    }`,
  `  }`,
  `}`,
  `typescript {`,
  `  bases {`,
  ...bases.map(renderBase),
  `  }`,
  `  projects {`,
  ...projectBlocks,
  `  }`,
  `}`,
  `packages {`,
  ...packageBlocks,
  `}`,
  ``,
].join("\n")

mkdirSync(outDir, { recursive: true })
writeFileSync(join(outDir, "workbench.pkl"), pkl)
writeFileSync(join(outDir, "workbench-subject.pkl"), `amends "${contractBase}InPlaceSubject.pkl"\n\nentrypoint = "https://github.com/phosphorco/monorepo"\n`)
const edges = [...new Set(circular)].sort()
writeFileSync(join(outDir, "circular-edges.json"), JSON.stringify({ "//": "Derived from the committed \"circular\": true marks (stand-in for AuthorityCycles.circularPackageEdges)", edges }, null, 2) + "\n")
const counts: Record<string, number> = {}
for (const g of gaps) counts[g.kind] = (counts[g.kind] ?? 0) + 1
writeFileSync(join(outDir, "gaps.json"), JSON.stringify({ packages: packages.length, bases: bases.map((b) => b.file), projects: projectFiles, circularEdges: edges.length, counts, gaps }, null, 2) + "\n")
console.log(JSON.stringify({ packages: packages.length, bases: bases.length, projects: projectFiles, circularEdges: edges.length, gaps: counts }))
