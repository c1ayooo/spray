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
| `pkg/load.go` | 18 | `LoadPorts` merges the instance port presets over the parsed built-ins (`ports = mergeInstancePortPresets(ports)`), so a hot port table survives the rebuild. `LoadFingers` uses a per-call copy of the engine registered through `pkg.SetFingerSource` (or `pkg/injectedFingerEngine`) instead of rebuilding from the resource bytes; the per-call `--finger-file`/URL files still load on top through `LoadDynamicFingers`, but onto the copy, so they never write the sdk's live container. `LoadTemplates` snapshots the built-in dictionaries, rules, mask keywords and extract presets right after its rebuild and re-applies their instance layers at the end (`SnapshotBuiltinDicts`/`SnapshotBuiltinRules`/`SnapshotBuiltinCommon`/`SnapshotBuiltinExtracts` and the matching `ReloadInstance*`). `LoadFoundKeys` prepends the instance found_keys documents before the built-in docs so an instance id wins. | `pkg/additions_fingers_test.go`, `pkg/additions_dicts_test.go`, `pkg/additions_rules_common_test.go`, `pkg/additions_proton_test.go`, `pkg/additions_extracts_test.go`, `pkg/additions_ports_test.go`; the engine's `tools/scan/engine/hot_spray_command_test.go`, `hot_spray_poc_test.go`, `hot_spray_resources_test.go` and `exts/4zrules/dicts_test.go` drive the pseudo-command path. | Delete the finger branch, the port merge line, the instance hooks and the fork-owned files; the command rebuilds from resources again. |
| `core/option.go` | 2 | `BuildPlugin`'s `--poc` branch calls `pkg.LoadPocTemplates(opt.PocConfig)` instead of the inline `LoadNeutron`/`LoadNeutronTemplatesFromDir` pair. With a runtime source the function uses the sdk neutron engine's current templates on a fresh slice and parses the per-call directory onto the same slice (dir first, so an explicit id wins); without a source it calls the same upstream functions. | `pkg/additions_pocs_test.go`; the engine's `tools/scan/engine/hot_spray_poc_test.go` drives the pseudo-command path. | Restore the inline if/else and delete `pkg/additions_pocs.go`; the command loads POCs from the resource bytes again. |
| `pkg/proton.go` | 3 | `LoadProtonTemplates` snapshots the built-in proton set after its reset and re-applies the `spray_proton` instance layer (`snapshotBuiltinProtonsLocked`/`reloadInstanceProtonsLocked`), so an instance template survives the rebuild and a removed one restores the built-in of the same id. | `pkg/additions_proton_test.go`; the engine's `tools/scan/engine/hot_spray_resources_test.go` drives the pseudo-command path. | Drop the two calls and `pkg/additions_proton.go`; a rebuild wipes the instance proton layer. |
| `core/run_with_args.go` | 4 | The pseudo-command snapshots the per-call globals before `Prepare` and restores them on the way out (`pkg.SnapshotPseudoCommandState`): the mask keywords and the proton set/scanner. `--keys`, `--prefix/--suffix/--ext` and a per-call `--extract-config` therefore never outlive the invocation. | `pkg/additions_proton_test.go` (snapshot restore) and the engine's `tools/scan/engine/hot_spray_resources_test.go` (per-call no-residue). | Drop the snapshot/defer; the per-call flags write the globals again. |

### Local patches

- **the `spray` pseudo-command uses the runtime finger engine (2026-12-01, 4zrcin 37 #04)** — `spraycore.RunWithArgs` (the model-facing `spray` command) calls `option.Prepare` → `LoadDynamicFingers` → `pkg.LoadFingers`, which rebuilt `pkg.FingerEngine` from `LoadConfig("http"/"socket")` on every call and overwrote the engine the sdk had injected, including the instance fingerprints. `LoadFingers` now prefers a per-call copy of a source registered by a runtime owner; `pkg/additions_fingers.go` (fork-owned) holds `SetFingerSource(func() *fingers.Engine)`, reads the source on every call, and copies the native finger slices and socket group so `--finger-file`/URL fingerprints appended by `LoadDynamicFingers` stay on the copy. The other engines, aliases, favicon data and port preset are shared read-only, so the sdk's live container is never written by a per-call flag. The sdk registers its live container through `spray/fingers_source.go` in the 4zgears spray module, and the engine's scan assembly calls it once.
  - hooks: `pkg/load.go` (3 added lines)
  - fork-owned files: `pkg/additions_fingers.go`, `pkg/additions_fingers_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_command_test.go` (add / second add / delete / rewrite / `--finger-file` / no-residue next call).
  - rollback: drop the `pkg/load.go` branch and the new files; the command rebuilds from resources again.
- **the `spray` pseudo-command uses the runtime POC set (2026-12-01, 4zrcin 37 #05)** — `BuildPlugin` (`--poc`) loaded the POC templates from `LoadConfig("neutron")` (the built-in `neutron.bin` plus cyberhub) or from `--poc-config` on every call, never from the sdk neutron engine, so the command missed hot-added instance POCs, kept running a deleted one and ran an overridden built-in's old version. `BuildPlugin` now calls `pkg.LoadPocTemplates`; with a source registered by `pkg.SetPocSource` it copies the source's current template slice (never writing it), parses and compiles a per-call `--poc-config` directory fresh, places that directory's templates first (an explicit per-call id wins) and rebuilds the finger/brute indexes. Without a source it calls the upstream `LoadNeutron` / `LoadNeutronTemplatesFromDir`, so the no-source behavior is unchanged. The sdk registers its live neutron set through `spray/pocs_source.go` in the 4zgears spray module, and the engine's scan assembly calls it once.
  - hooks: `core/option.go` (2 added lines against the pinned base; the replacement removed the old if/else)
  - fork-owned files: `pkg/additions_pocs.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_poc_test.go` (add / second add / delete / built-in override / `--poc-config` per-call + no-residue).
  - rollback: restore the inline `LoadNeutron`/`LoadNeutronTemplatesFromDir` branch and delete `pkg/additions_pocs.go`; the command loads POCs from resources again.

- **the spray extract instance layer (2026-12-01, 4zrcin 37 #11a)** — `LoadTemplates` rebuilds `pkg.ExtractRegexps` from the `extract` resource bytes on every call, so an instance preset written into the map would vanish at the next rebuild, and `spray --extract <name>` resolves preset names through the proton template set (id `spray-<name>`, id `<name>` or tag `<name>`), so a new instance name filtered the scanner down to nothing. `pkg/additions_extracts.go` (fork-owned) holds the typed layer: `SnapshotBuiltinExtracts`, `ReloadInstanceExtracts`, `SetInstanceExtracts`, `AddInstanceExtract`, `RemoveInstanceExtract`, `InstanceExtracts`; the name is the identity and an instance preset also registers a proton template `custom-<name>` built from its regexps, re-registered after each `LoadTemplates` reset. Removing an entry restores the built-in of the same name or drops the name. The rule brick is the only caller.
  - hooks: `pkg/load.go` (2 added lines: `SnapshotBuiltinExtracts` and `ReloadInstanceExtracts`; cumulative 17)
  - fork-owned files: `pkg/additions_extracts.go`, `pkg/additions_extracts_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_extract_test.go` (add / rewrite / delete / second change through `spray --extract <name>`).
  - rollback: drop the two `pkg/load.go` calls and the two files; `--extract` reads only the resource bytes and tag-resolved built-ins again.
- **the dictionary runtime layer (2026-12-01, 4zrcin 37 #07)** — `LoadTemplates` rebuilds `pkg.Dicts` from the resource bytes on every call, so an instance dictionary written into the map would vanish at the next rebuild. `pkg/additions_dicts.go` (fork-owned) holds a typed instance layer: `AddInstanceDict`, `RemoveInstanceDict`, `SetInstanceDicts`, `ReloadInstanceDicts`, `InstanceDicts`; names are compared with `.txt` trimmed like spray loads them. `LoadTemplates` snapshots the built-ins after its own rebuild and re-applies the instance layer at the end; removing an entry restores the built-in of the same name, or removes the name when there is none. The rule brick is the only caller. A dictionary in `pkg.Dicts` shadows a same-named disk file (`LoadFileToSlice` checks the map first, with a warning), which is the same behavior a built-in preset already had.
  - hooks: `pkg/load.go` (4 added lines: `SnapshotBuiltinDicts`, `ReloadInstanceDicts` and their comment)
  - fork-owned files: `pkg/additions_dicts.go`, `pkg/additions_dicts_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `exts/4zrules/dicts_test.go` through `spraycore.RunWithArgs -d`.
  - rollback: drop the two `pkg/load.go` calls and the new files; a reload wipes instance dictionaries again.
- **the spray rule, keyword and proton instance layers (2026-12-01, 4zrcin 37 #08)** — the pseudo-command reads `spray_rule` through `pkg.Rules`, `spray_common` through the words mask's `SpecialWords`, and the proton templates through `pkg.LoadProtonTemplates`/`pkg.LoadFoundKeys`; all of them are rebuilt from the resource bytes, so instance entries would vanish and a per-call flag would write the shared globals. Fork-owned layers now hold the instance entries: `additions_rules.go` (`AddInstanceRule`/`RemoveInstanceRule`/`SetInstanceRules`/`ReloadInstanceRules`/`InstanceRules`), `additions_common.go` (`AddInstanceCommon`/`RemoveInstanceCommon`/`SetInstanceCommon`/`ReloadInstanceCommon`/`InstanceCommon`), and `additions_proton.go` (`AddInstanceProton`/`AddInstanceProtonAuto`/`RemoveInstanceProton`/`SetInstanceProtons`/`InstanceProtons` for `spray_proton` and `found_keys`; `ProtonKindOf` routes by the `keys` tag). `LoadTemplates` snapshots the built-in rules/keywords and re-applies the instance layers; `LoadProtonTemplates` snapshots the built-in proton set and re-applies the `spray_proton` layer; `LoadFoundKeys` prepends the `found_keys` instance docs so an instance id wins. `SnapshotPseudoCommandState` (called by `RunWithArgs`) snapshots the mask keywords and the proton set/scanner and restores them after the invocation, so `--keys`, `--prefix/--suffix/--ext` and a per-call `--extract-config` do not outlive the call.
  - hooks: `pkg/load.go` (8 added here; cumulative 15 with #04/#07 and the gofmt import order), `pkg/proton.go` (3), `core/run_with_args.go` (4)
  - fork-owned files: `pkg/additions_rules.go`, `pkg/additions_common.go`, `pkg/additions_proton.go`, `pkg/additions_percall.go`, `pkg/additions_rules_common_test.go`, `pkg/additions_proton_test.go`
  - tests: `go test ./pkg ./core` (the upstream `TestE2E_CrawlHonorsMaxLength` failure predates this branch); the end-to-end proof is the engine's `tools/scan/engine/hot_spray_resources_test.go` (rule / keyword / spray_proton / found_keys: add, rewrite, delete, second change; per-call `--append-rule`/`--filter-rule`/`--keys`/`--suffix` no-residue).
  - rollback: drop the snapshot calls in `pkg/load.go` and `pkg/proton.go`, the `RunWithArgs` defer and the four new files; the pseudo-command reads only the resource bytes again.

- **the spray port presets have an instance layer (2026-12-01, 4zrcin 37 #10)** — `LoadPorts` rebuilt `pkg.PortPreset` from `LoadConfig("port")` on every `pkg.Load()` (the pseudo-command calls it per invocation), so a hot preset could not be expressed and a same-name built-in could not be overridden. Fork-owned `pkg/additions_ports.go` holds `SetInstancePortPresets` / `AddInstancePortPreset` / `RemoveInstancePortPreset` / `InstancePortPresets`; `LoadPorts` snapshots the built-ins and merges the instance layer over them (same name replaces ports and tags, a new name is appended), so an entry survives a rebuild and a removed one restores the built-in.
  - hooks: `pkg/load.go` (1 added line on top of the row above)
  - fork-owned files: `pkg/additions_ports.go`, `pkg/additions_ports_test.go`
  - tests: `go test ./pkg ./core`; the engine's `tools/scan/engine/hot_ports_test.go` reads the same preset from spray and zombie after one write.
  - rollback: delete the merge line and the new file; `LoadPorts` rebuilds from the bytes only.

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
- `pkg/additions_rules.go` — the instance spray-rule layer
  (`AddInstanceRule` / `RemoveInstanceRule` / `SetInstanceRules` /
  `ReloadInstanceRules` / `InstanceRules`) and its built-in snapshot.
- `pkg/additions_common.go` — the instance mask-keyword layer
  (`AddInstanceCommon` / `RemoveInstanceCommon` / `SetInstanceCommon` /
  `ReloadInstanceCommon` / `InstanceCommon`) over the words library's
  `SpecialWords`.
- `pkg/additions_proton.go` — the instance `spray_proton`/`found_keys` layer
  (`AddInstanceProton` / `AddInstanceProtonAuto` / `RemoveInstanceProton` /
  `SetInstanceProtons` / `InstanceProtons`, `ProtonKindOf`) and the built-in
  proton snapshot.
- `pkg/additions_percall.go` — the pseudo-command per-call snapshot
  (`SnapshotPseudoCommandState`) for the mask keywords and the proton
  set/scanner.
- `pkg/additions_extracts.go` — the instance extract-preset layer
  (`AddInstanceExtract` / `RemoveInstanceExtract` / `SetInstanceExtracts` /
  `ReloadInstanceExtracts` / `InstanceExtracts` / `SnapshotBuiltinExtracts`)
  and the `custom-<name>` proton template registration.
- `pkg/additions_rules_common_test.go`, `pkg/additions_proton_test.go`,
  `pkg/additions_extracts_test.go` — the layer cover/restore/reload and the
  per-call snapshot tests.

- `pkg/additions_ports.go` — the port-preset instance layer:
  `SetInstancePortPresets` / `AddInstancePortPreset` /
  `RemoveInstancePortPreset` / `InstancePortPresets`, plus
  `mergeInstancePortPresets`, which `LoadPorts` calls with the parsed
  built-ins. The name is the preset name (`top1`, `web`, ...), matched
  case-insensitively.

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
