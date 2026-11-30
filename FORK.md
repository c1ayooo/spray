# 4zrcin fork of spray

4zrcin uses this fork of [chainreactors/spray](https://github.com/chainreactors/spray)
for the scan node's spray engine. The module path stays
`github.com/chainreactors/spray`; the module root is the repository root.

The engine (`cyber-harness`) and the shell (`4zrcin`) both consume the
maintained branch through a `replace`:

```
github.com/chainreactors/spray => github.com/c1ayooo/spray <pseudo-version>
```

## Remotes and branches

| Remote | Branch | Role |
|---|---|---|
| `upstream` | `master` | Upstream source: https://github.com/chainreactors/spray |
| `origin` | `master` | Mirror branch: https://github.com/c1ayooo/spray |
| `origin` | `4z/additions` | Maintained 4zrcin fork |

`origin/master` is byte-identical to `upstream/master` at fork creation
(`05f6082324e7f7731e93f43985092ab4b375f104`). It is a mirror and must never be
modified; all fork work lands on `4z/additions`.

The maintained branch is cut from the commit 4zrcin pins:
`7ce7b850d447858906fa0bc7415fc5dd589b748a`
(`v1.3.3-0.20260704194611-7ce7b850d447`). That commit is on `master`, older
than the mirror's current tip.

## Sync upstream

Fetch the mirror and upstream separately, then rebase the maintained branch
onto the upstream commit 4zrcin wants to pin:

```sh
git remote add upstream https://github.com/chainreactors/spray   # once
git fetch origin
git fetch upstream
git rev-list --left-right --count upstream/master...origin/4z/additions
git worktree add -b chore/spray-sync ../spray-sync origin/4z/additions
git -C ../spray-sync rebase upstream/master
```

Run the tests below on the rebased branch. Publish the result as a fast-forward
of `origin/4z/additions`; never force-push `origin/master`. After publishing,
bump the pseudo-version in both `go.mod` files (cyber-harness and 4zrcin),
run `go mod tidy` there, and rebuild both repositories.

## Local patches

### Registered upstream files by exact path

| Upstream file | Patch | Budget | Reason | Test | Rollback |
| --- | --- | --- | --- | --- | --- |
| `pkg/load.go` | 7 | `LoadFingers` uses a per-call copy of the engine registered through `pkg.SetFingerSource` (or `pkg/injectedFingerEngine`) instead of rebuilding from the resource bytes; the per-call `--finger-file`/URL files still load on top through `LoadDynamicFingers`, but onto the copy, so they never write the sdk's live container. The source is a live closure, so an sdk `Reload` is visible on the next call. `LoadTemplates` snapshots the built-in dictionaries right after its rebuild and re-applies the instance layer at the end (`SnapshotBuiltinDicts` / `ReloadInstanceDicts`). | `pkg/additions_fingers_test.go`, `pkg/additions_dicts_test.go`; the engine's `tools/scan/engine/hot_spray_command_test.go` and `exts/4zrules/dicts_test.go` drive the pseudo-command path. | Delete the finger branch and the two dictionary calls plus the fork-owned files; the command rebuilds from resources again. |
| `core/option.go` | 3 | `BuildPlugin`'s `--poc` branch calls `pkg.LoadPocTemplates(opt.PocConfig)` instead of the inline `LoadNeutron`/`LoadNeutronTemplatesFromDir` pair. With a runtime source the function uses the sdk neutron engine's current templates on a fresh slice and parses the per-call directory onto the same slice (dir first, so an explicit id wins); without a source it calls the same upstream functions. | `pkg/additions_pocs_test.go`; the engine's `tools/scan/engine/hot_spray_poc_test.go` drives the pseudo-command path. | Restore the inline if/else and delete `pkg/additions_pocs.go`; the command loads POCs from the resource bytes again. |

### Local patches

- **the `spray` pseudo-command uses the runtime finger engine (2026-12-01, 4zrcin 37 #04)** — `spraycore.RunWithArgs` (the model-facing `spray` command) calls `option.Prepare` → `LoadDynamicFingers` → `pkg.LoadFingers`, which rebuilt `pkg.FingerEngine` from `LoadConfig("http"/"socket")` on every call and overwrote the engine the sdk had injected, including the instance fingerprints. `LoadFingers` now prefers a per-call copy of a source registered by a runtime owner; `pkg/additions_fingers.go` (fork-owned) holds `SetFingerSource(func() *fingers.Engine)`, reads the source on every call, and copies the native finger slices and socket group so `--finger-file`/URL fingerprints appended by `LoadDynamicFingers` stay on the copy. The other engines, aliases, favicon data and port preset are shared read-only, so the sdk's live container is never written by a per-call flag. The sdk registers its live container through `spray/fingers_source.go` in the 4zgears spray module, and the engine's scan assembly calls it once.
  - hooks: `pkg/load.go` (3 added lines)
  - fork-owned files: `pkg/additions_fingers.go`, `pkg/additions_fingers_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_command_test.go` (add / second add / delete / rewrite / `--finger-file` / no-residue next call).
  - rollback: drop the `pkg/load.go` branch and the new files; the command rebuilds from resources again.
- **the `spray` pseudo-command uses the runtime POC set (2026-12-01, 4zrcin 37 #05)** — `BuildPlugin` (`--poc`) loaded the POC templates from `LoadConfig("neutron")` (the built-in `neutron.bin` plus cyberhub) or from `--poc-config` on every call, never from the sdk neutron engine, so the command missed hot-added instance POCs, kept running a deleted one and ran an overridden built-in's old version. `BuildPlugin` now calls `pkg.LoadPocTemplates`; with a source registered by `pkg.SetPocSource` it copies the source's current template slice (never writing it), parses and compiles a per-call `--poc-config` directory fresh, places that directory's templates first (an explicit per-call id wins) and rebuilds the finger/brute indexes. Without a source it calls the upstream `LoadNeutron` / `LoadNeutronTemplatesFromDir`, so the no-source behavior is unchanged. The sdk registers its live neutron set through `spray/pocs_source.go` in the 4zgears spray module, and the engine's scan assembly calls it once.
  - hooks: `core/option.go` (3 added lines)
  - fork-owned files: `pkg/additions_pocs.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_poc_test.go` (add / second add / delete / built-in override / `--poc-config` per-call + no-residue).
  - rollback: restore the inline `LoadNeutron`/`LoadNeutronTemplatesFromDir` branch and delete `pkg/additions_pocs.go`; the command loads POCs from resources again.

- **the dictionary runtime layer (2026-12-01, 4zrcin 37 #07)** — `LoadTemplates` rebuilds `pkg.Dicts` from the resource bytes on every call, so an instance dictionary written into the map would vanish at the next rebuild. `pkg/additions_dicts.go` (fork-owned) holds a typed instance layer: `AddInstanceDict`, `RemoveInstanceDict`, `SetInstanceDicts`, `ReloadInstanceDicts`, `InstanceDicts`; names are compared with `.txt` trimmed like spray loads them. `LoadTemplates` snapshots the built-ins after its own rebuild and re-applies the instance layer at the end; removing an entry restores the built-in of the same name, or removes the name when there is none. The rule brick is the only caller. A dictionary in `pkg.Dicts` shadows a same-named disk file (`LoadFileToSlice` checks the map first, with a warning), which is the same behavior a built-in preset already had.
  - hooks: `pkg/load.go` (4 added lines: `SnapshotBuiltinDicts`, `ReloadInstanceDicts` and their comment)
  - fork-owned files: `pkg/additions_dicts.go`, `pkg/additions_dicts_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `exts/4zrules/dicts_test.go` through `spraycore.RunWithArgs -d`.
  - rollback: drop the two `pkg/load.go` calls and the new files; a reload wipes instance dictionaries again.

### Fork-owned files

- `pkg/additions.go` — placeholder (package clause plus a comment). The typed
  runtime interfaces (add / remove / replace / reload for each resource kind)
  land here in later tickets. They are fork-owned files, not edits to upstream
  files.
- `pkg/additions_fingers.go` — the live finger-engine source
  (`SetFingerSource` / `injectedFingerEngine`) and its per-call copy
  (`perCallFingerEngine`) read by `LoadFingers`.
- `pkg/additions_fingers_test.go` — pins that the source is read again on every
  call, that the per-call file never writes the live source, and that the next
  call has no residue.
- `pkg/additions_pocs.go` — the live POC template source
  (`SetPocSource` / `injectedPocTemplates`) and the per-command loader
  (`LoadPocTemplates`, `loadPocDirTemplates`, `installPocTemplates`) read by
  `BuildPlugin`'s `--poc` branch.
- `pkg/additions_dicts.go` — the instance dictionary layer
  (`AddInstanceDict` / `RemoveInstanceDict` / `SetInstanceDicts` /
  `ReloadInstanceDicts` / `InstanceDicts`) and its built-in snapshot.
- `pkg/additions_dicts_test.go` — pins cover, restore, whole-layer replace and
  survival across a `LoadTemplates` rebuild.

## Tests

```sh
go test ./...
```

State of the base commit, recorded at fork creation (2026-12-01):

- `go test ./...` fails `TestE2E_CrawlHonorsMaxLength` in `./core`
  (`crawl followed a link located beyond --max-length 1KB`). Reproduced twice
  at the base commit, so it is an upstream test failure at the pin, not
  environment noise.
- All other packages pass.

The maintained branch must not add failures: compare its result with the base
commit above.

## Build

```sh
go build ./...
```

The engine and the shell build the module through their `replace`.

## Rule

- Fork = upstream plus pure additions. Logic lives in fork-owned new files.
- An upstream file may carry a registered hook only: at most 20 added lines
  per file, with the edit listed by exact path under "Registered upstream
  files by exact path" (tests, docs and manifests are registered without a
  budget; `go.mod`/`go.sum` lines are accounted line by line).
- Never modify the mirror branch (`origin/master`); all work lands on
  `4z/additions`.
- Keep the exported surface additive: new files may export new types and
  functions; upstream declarations are not changed or removed.
- Before pushing, run the full test command above and compare with the base
  commit's recorded result. Anything new is a regression.
