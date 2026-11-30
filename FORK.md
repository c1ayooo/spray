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
| `pkg/load.go` | 7 | `LoadFingers` uses the engine registered through `pkg.SetFingerSource` (or `pkg/injectedFingerEngine`) instead of rebuilding from the resource bytes; the per-call `--finger-file`/URL files still load on top through `LoadDynamicFingers`. The source is a live closure, so an sdk `Reload` is visible on the next call. `LoadTemplates` snapshots the built-in dictionaries right after its rebuild and re-applies the instance layer at the end (`SnapshotBuiltinDicts` / `ReloadInstanceDicts`). | `pkg/additions_fingers_test.go`, `pkg/additions_dicts_test.go`; the engine's `tools/scan/engine/hot_spray_command_test.go` and `exts/4zrules/dicts_test.go` drive the pseudo-command path. | Delete the finger branch and the two dictionary calls plus the fork-owned files; the command rebuilds from resources again. |

### Local patches

- **the `spray` pseudo-command uses the runtime finger engine (2026-12-01, 4zrcin 37 #04)** — `spraycore.RunWithArgs` (the model-facing `spray` command) calls `option.Prepare` → `LoadDynamicFingers` → `pkg.LoadFingers`, which rebuilt `pkg.FingerEngine` from `LoadConfig("http"/"socket")` on every call and overwrote the engine the sdk had injected, including the instance fingerprints. `LoadFingers` now prefers a source registered by a runtime owner; `pkg/additions_fingers.go` (fork-owned) holds `SetFingerSource(func() *fingers.Engine)` and reads the source on every call. The sdk registers its live container through `spray/fingers_source.go` in the 4zgears spray module, and the engine's scan assembly calls it once. `--finger-file` and URL fingerprints still stack on the injected engine in `LoadDynamicFingers`.
  - hooks: `pkg/load.go` (3 added lines)
  - fork-owned files: `pkg/additions_fingers.go`, `pkg/additions_fingers_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_command_test.go`.
  - rollback: drop the `pkg/load.go` branch and the new files; the command rebuilds from resources again.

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
  (`SetFingerSource` / `injectedFingerEngine`) read by `LoadFingers`.
- `pkg/additions_fingers_test.go` — pins that the source replaces the rebuild
  and is read again on every call.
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
