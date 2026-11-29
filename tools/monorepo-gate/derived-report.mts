// Gate step 3: compare every package's declared (committed) exports with the
// exports the 0.15 rule derives (TestDerivedExportsDump), list the conforming
// packages for step 2, and cross-check the census split.
// usage: bun derived-report.mts <derived-exports.json> <out-dir> [census rule-deviations.json]
// Without a census file the cross-check is skipped.
import { readFileSync, writeFileSync } from "node:fs"
const [dumpPath, out, censusPath] = process.argv.slice(2)
type Entry = { package: string; directory: string; declared: Record<string, string> | null; derived: Record<string, string> | null; refusal?: string }
const entries = JSON.parse(readFileSync(dumpPath, "utf8")) as Entry[]
const census = censusPath ? JSON.parse(readFileSync(censusPath, "utf8")) : { rows: [] }
const censusDeviating = new Set<string>(census.rows.map((row: any) => row.pkg))
const conforming: string[] = []
const deviating: any[] = []
for (const entry of entries) {
  const declared = entry.declared ?? {}, derived = entry.derived ?? {}
  const derivedMinusCommitted = Object.keys(derived).filter((k) => declared[k] !== derived[k]).sort().map((k) => ({ key: k, target: derived[k] }))
  const committedMinusDerived = Object.keys(declared).filter((k) => derived[k] !== declared[k]).sort().map((k) => ({ key: k, target: declared[k] }))
  if (!entry.refusal && derivedMinusCommitted.length === 0 && committedMinusDerived.length === 0) conforming.push(entry.package)
  else deviating.push({ package: entry.package, directory: entry.directory, census: censusDeviating.has(entry.package) ? "deviating" : "conforming", refusal: entry.refusal, derivedMinusCommitted, committedMinusDerived })
}
const conformingSet = new Set(conforming)
const censusConformingNowDeviating = deviating.filter((d) => d.census === "conforming")
const censusDeviatingNowConforming = entries.filter((e) => conformingSet.has(e.package) && censusDeviating.has(e.package)).map((e) => e.package)
writeFileSync(`${out}/conforming.txt`, conforming.sort().join("\n") + "\n")
writeFileSync(`${out}/deviating.json`, JSON.stringify(deviating, null, 1) + "\n")
const lines = [
  `# Derived exports vs committed exports`,
  ``,
  `${entries.length} packages: **${conforming.length} conform** (switched to DerivedExports in R15c), **${deviating.length} deviate**${deviating.some((d) => d.refusal) ? `, ${deviating.filter((d) => d.refusal).length} of them refused by the rule` : ""}.`,
  `Census (top-level src/*.ts rule): ${entries.length - entries.filter((e) => censusDeviating.has(e.package)).length} conforming, ${entries.filter((e) => censusDeviating.has(e.package)).length} deviating.`,
  ``,
  `## Census-conforming packages that deviate under the 0.15 rule (${censusConformingNowDeviating.length})`,
  ``,
  ...censusConformingNowDeviating.map((d) => `- \`${d.package}\`: ${d.refusal ? `refused: ${d.refusal.split(". Derived exports rule")[0]}; ` : ""}derived−committed ${JSON.stringify(d.derivedMinusCommitted.map((x: any) => x.key))}, committed−derived ${JSON.stringify(d.committedMinusDerived.map((x: any) => x.key))}`),
  ``,
  `## Census-deviating packages that conform under the 0.15 rule (${censusDeviatingNowConforming.length})`,
  ``,
  ...censusDeviatingNowConforming.map((p) => `- \`${p}\``),
  ``,
  `## Every deviating package (${deviating.length})`,
  ``,
  `| Package | Census | Refusal | derived − committed | committed − derived |`,
  `| --- | --- | --- | --- | --- |`,
  ...deviating.map((d) => `| \`${d.package}\` | ${d.census} | ${d.refusal ? d.refusal.split(". Derived exports rule")[0].replace(/\|/g, "\\|") : ""} | ${d.derivedMinusCommitted.length}: ${d.derivedMinusCommitted.slice(0, 6).map((x: any) => `\`${x.key}\``).join(", ")}${d.derivedMinusCommitted.length > 6 ? ", …" : ""} | ${d.committedMinusDerived.length}: ${d.committedMinusDerived.slice(0, 6).map((x: any) => `\`${x.key}\``).join(", ")}${d.committedMinusDerived.length > 6 ? ", …" : ""} |`),
  ``,
]
writeFileSync(`${out}/DERIVED-REPORT.md`, lines.join("\n"))
console.log(JSON.stringify({ packages: entries.length, conforming: conforming.length, deviating: deviating.length, refused: deviating.filter((d) => d.refusal).length, censusConformingNowDeviating: censusConformingNowDeviating.map((d) => d.package), censusDeviatingNowConforming }, null, 1))
