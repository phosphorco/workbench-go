#!/usr/bin/env bun
// An independent re-implementation of the contract 0.15 derived-exports rule
// (default roots src -> "", testing/src -> "testing"), written from the spec
// rather than from the Go code. It reads a monorepo checkout's working tree
// minus gitignored files and its committed package.json exports, and writes
// the packages whose committed exports equal the derived ones (one per line).
// The gate requires this list to equal the one the Go rule produces.
//
// usage: bun independent-rule.mts <monorepo> <out-conforming.txt>
import { readFileSync, writeFileSync } from "node:fs"
import { execFileSync } from "node:child_process"

const [repo, out] = process.argv.slice(2)
const files = execFileSync("git", ["-C", repo, "ls-files", "-co", "--exclude-standard"], { encoding: "utf8", maxBuffer: 1 << 29 })
  .split("\n").filter(Boolean)
const manifest = /^((?:pkg\/@[^/]+\/[^/]+|pkg\/@[^/]+\/examples\/[^/]+|pkg\/@[^/]+\/[^/]+\/examples\/[^/]+|pkg\/@[^/]+\/[^/]+\/examples\/[^/]+\/packages\/[^/]+|examples\/[^/]+|examples\/[^/]+\/packages\/[^/]+))\/package\.json$/
type Pkg = { name: string; dir: string; exports: Record<string, string>; files: string[] }
const pkgs: Pkg[] = []
for (const file of files) {
  const match = manifest.exec(file)
  if (!match) continue
  const json = JSON.parse(readFileSync(`${repo}/${file}`, "utf8"))
  pkgs.push({ name: json.name, dir: match[1], exports: typeof json.exports === "string" ? { ".": json.exports } : (json.exports ?? {}), files: [] })
}
const byDepth = [...pkgs].sort((a, b) => b.dir.length - a.dir.length)
for (const file of files) {
  if (file.includes("node_modules/")) continue
  const owner = byDepth.find((p) => file.startsWith(p.dir + "/"))
  if (owner) owner.files.push(file.slice(owner.dir.length + 1))
}

const roots: [string, string][] = [["src", ""], ["testing/src", "testing"]]
const stem = /^[A-Z][A-Za-z0-9]*(?:[.-][a-z0-9]+)*$/
const kebab = /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/
const pascal = /^[A-Z][A-Za-z0-9]*$/
// Returns the derived map, or a refusal.
const derive = (p: Pkg): Record<string, string> | string => {
  const result: Record<string, string> = {}
  for (const [root, prefix] of roots) {
    for (const file of p.files) {
      if (!file.startsWith(root + "/")) continue
      const relative = file.slice(root.length + 1)
      const parts = relative.split("/")
      const name = parts.pop()!
      const extension = [".tsx", ".mts", ".ts"].find((e) => name.endsWith(e))
      if (!extension) continue
      const base = name.slice(0, -extension.length)
      if (base.endsWith(".d")) continue
      if (parts.some((d) => d === "internal" || d === "__tests__" || d.startsWith("."))) continue
      if (/\.(test|spec)(\.|$)/.test(base)) continue
      if (base === "index") return `barrel ${file}`
      if (!stem.test(base)) continue
      const bad = parts.find((d) => !kebab.test(d) && !pascal.test(d))
      if (bad) return `directory ${bad} in ${file}`
      const key = "./" + [prefix, ...parts, base].filter(Boolean).join("/")
      if (result[key]) return `collision ${key}`
      result[key] = `./${root}/${relative}`
    }
  }
  return Object.keys(result).length === 0 ? "no module" : result
}
const conforming: string[] = []
for (const p of pkgs) {
  const derived = derive(p)
  if (typeof derived === "string") continue
  const keys = new Set([...Object.keys(derived), ...Object.keys(p.exports)])
  if ([...keys].every((k) => derived[k] === p.exports[k])) conforming.push(p.name)
}
writeFileSync(out, conforming.sort().join("\n") + "\n")
console.log(JSON.stringify({ packages: pkgs.length, conforming: conforming.length }))
