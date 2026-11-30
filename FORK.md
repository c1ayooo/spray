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

None. The maintained branch adds no hooks to upstream files; it carries only
fork-owned new files.

| Upstream file | Patch | Budget | Reason | Test | Rollback |
| --- | --- | --- | --- | --- | --- |
| — | — | — | — | — | — |

### Local patches

None.

### Fork-owned files

- `pkg/additions.go` — placeholder (package clause plus a comment). The typed
  runtime interfaces (add / remove / replace / reload for each resource kind)
  land here in later tickets. They are fork-owned files, not edits to upstream
  files.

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
