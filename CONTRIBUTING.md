# Contributing to Gemara

The project welcomes your contributions whether they be:

* reporting an [issue](https://github.com/gemaraproj/gemara/issues/new/choose)
* making a code contribution ([create a fork](https://github.com/gemaraproj/gemara/fork))
* updating our [docs](https://github.com/gemaraproj/gemara/blob/main/README.md)

Before you start, read the [contributing page](https://gemara.openssf.org/community/contributing)
on the website. It covers when to open an issue or a proposal, triage, and
assignment. AI coding agents should also follow [AGENTS.md](AGENTS.md).

## Prerequisites and local verification

Gemara supports local development and verification on **Linux**, **macOS**, and **Windows** (with **GNU `make`** and **Git for Windows** installed for Makefile targets and Go tests; Windows support does not extend to running `cmd/` tools standalone beyond how the `Makefile` invokes them).

Install the following tools before running checks locally:

* **Go:** `1.26` or later (see [cmd/go.mod](cmd/go.mod); [test/go.mod](test/go.mod) targets `1.25.0`, and CI uses `cmd/go.mod`).
* **CUE CLI:** `v0.15.4` (the version pinned in [validate-cue](.github/actions/validate-cue/action.yml) and [release.yml](.github/workflows/release.yml)). Newer CUE releases (such as `v0.18.0`) reject the module's current alias syntax. If you install `cue` via `go install`, ensure `$(go env GOPATH)/bin` is on your `PATH` (for example, in `~/.bashrc` for Git Bash or in Windows User Environment Variables).
* **GNU `make` and Git for Windows (recommended on Windows):** On Windows, the [Makefile](Makefile) automatically locates Git for Windows (`sh.exe`) when `make` is installed.
* **GitHub CLI (`gh`, optional):** Only required for `make breaking-check` to download the latest `v1` release baseline (authenticate with `gh auth login` and verify with `gh auth status`).
* **`curl` (optional):** Only required for `make lintinsights`.

### Running checks without `make` (Windows PowerShell / direct CLI)

If you do not have `make` installed, run the equivalent commands directly from the repository root:

| Check | `make` target | Direct CLI / PowerShell equivalent |
|:------|:--------------|:-----------------------------------|
| Format CUE schemas | `make cuefmtcheck` | `cue fmt --check --files .` (auto-format with `cue fmt .`) |
| Validate CUE syntax | `make lintcue` | `cue eval . --all-errors` |
| Tidy CUE module | `make tidy` | `cue mod tidy` |
| Run schema & CLI tests | `make test` | `go -C test test -v -count=1 ./...` and `go -C cmd test -v -count=1 ./...` |

> [!NOTE]
> Keep `-count=1` when running `go test`: the tests read the `*.cue` schemas at runtime, which Go's test cache does not track. Windows PowerShell 5.1 does not support `&&`; note that `;` (or running multiple commands together) is **not** conditional and still runs the second command even if the first fails, overwriting `$LASTEXITCODE`. Run each command separately and check each command's exit status (`$LASTEXITCODE`) or output before continuing.

### Windows line endings (`CRLF` vs. `LF`)

[.gitattributes](.gitattributes) enforces `LF` line endings on `*.cue` files and `cmd/internal/cmd/testdata/*.yaml` for fresh clones regardless of `core.autocrlf`.

If you have an **existing Windows checkout** cloned before `.gitattributes` was added and hit `CRLF` failures in `cue mod tidy`, `cue fmt --check --files .`, or `TestGoldenDocument`, refresh tracked line endings safely without losing local work (or start from a fresh clone if preferred):

1. Resolve any active merge or rebase conflicts, and back up local edits in any tracked files marked `assume-unchanged` or `skip-worktree` (check `git ls-files -v` — those flags hide edits from `git status` and `git stash`).
2. Check `git status`. **Only if** you have uncommitted changes, stash them (`git stash push -u -m "pre-eol-refresh"`) and **verify** the command succeeded and `git status` is clean before continuing. If `git stash push` fails, stop here.
3. Re-apply `.gitattributes` line endings across tracked files:
   ```sh
   git rm --cached -r .
   git reset --hard
   ```
4. **Only if Step 2 created a stash**, confirm it with `git stash list` and restore that specific entry (for example, `git stash pop 'stash@{0}'` for `"pre-eol-refresh"`) so you do not accidentally pop an unrelated older stash.
   
## PR guidelines

All changes to the repository should be made via PR ([OSPS-AC-03](https://baseline.openssf.org/#osps-ac-03)).

PRs MUST meet the following criteria:

* Clear title that conforms to the [Conventional Commits spec](https://www.conventionalcommits.org/)
* Descriptive commit message
* DCO signoff (via `git commit -s` -- [OSPS-LE-01](https://baseline.openssf.org/#osps-le-01))
* All checks must pass ([OSPS-QA-04](https://baseline.openssf.org/#osps-qa-04))

### Useful make tasks when making schema changes

Make sure to update `schema-nav.yml` in the [website repository](https://github.com/gemaraproj/website) after adding, renaming, or removing a schema definition in a `.cue` file.
For instance, if you add a new `#NewSchema` definition to `controlcatalog.cue`, add it to the matching entry in the website's `schema-nav.yml`:
```yaml
  - title: "Control Catalog"
    filename: "controlcatalog"
    layer: 2
    schemas:
      - "ControlCatalog"
      - "Control"
      - "AssessmentRequirement"
      - "NewSchema" # new schema added
```

Use `cue fmt .` and `make cuefmtcheck` to ensure proper formatting and `make lintcue` to validate the syntax of your changes. If you forget to do this before opening a PR and your changes are invalid, the [CI workflow](.github/workflows/ci.yml) will fail and alert you.

### Adding a test fixture

Each file under `test/test-data/` or `examples/` needs a row in `test/test-data/fixtures.yaml`, kept sorted by file path. The row is the test case: `make test` validates the file against the row's `definition` and checks `schema.expect` (`ok` or `invalid`) and, on an invalid row, that some error contains `schema.cue-error`. An invalid row may also list `schema.cue-excludes`: substrings that no error for the file may contain, checked against every error the file has. Base a new `bad-` file on a valid one and break exactly one rule. If a file has no row, `make test` fails and prints a draft row to fill in.

### Adding a uniqueness check

To require unique ids in a list, map each id to a string that names the entry's position, using the list's YAML field name:

```cue
// control ids must be unique
_uniqueControlIds: {for i, c in controls {(c.id): "controls[\(i)]"}}
```

Keep the `//` comment. The OpenAPI projection lists it under `x-rules`, and `make genopenapi` fails on a check that has no comment directly above it, or above its enclosing `if` block.

A duplicate then fails with `_uniqueControlIds."CTL01": conflicting values "controls[3]" and "controls[0]"`, which tells the user which two entries clash. Storing the bare index `i` gives `conflicting values 3 and 0`, which reads like a type error.

- For a field declared with an alias, use the YAML name, not the alias: `"retention-obligations[\(i)]"`, not `"RO[\(i)]"`.
- To reserve a value, pre-seed the struct with a string that names it, e.g. `{(#CollectedAtAnchor): #CollectedAtAnchor, for i, a in RA {...}}`.
- Avoid checks that compare every entry with every other (`list.UniqueItems()` per id, `error()` with a custom message). They slow down quadratically: a catalog with a few thousand entries takes many seconds to validate.

### Adding a new artifact type

Adding a new artifact type requires schema changes, test data, and documentation updates. Follow the checklist below.

| **Step** | **Action**                                                                                    |
|:---------|:----------------------------------------------------------------------------------------------|
| 1        | Define the new `#YourArtifact` definition in its own `yourartifact.cue` file with a file-level `@gemara(status="…")` attribute (see [Projection directives](#projection-directives)) |
| 2        | Add `"YourArtifact"` to the `#ArtifactType` enum in `metadata.cue`                            |
| 3        | Add an entry for the new file to `schema-nav.yml` in the [website repo](https://github.com/gemaraproj/website), listing the artifact and every struct, enum, and alias it adds (unlisted definitions get no docs page), with a `layer:` value where applicable |
| 4        | Create a valid test data file in `test/test-data/` (prefix with `good-`)                      |
| 5        | Add a row for each new file (see [Adding a test fixture](#adding-a-test-fixture))             |
| 6        | Run `cue vet -d '#YourArtifact' . test/test-data/good-your-artifact.yaml` to validate locally |
| 7        | Run `cue fmt .` and `make cuefmtcheck` to verify formatting                                   |
| 8        | Run `make lintcue` and `make test` to confirm all checks pass                                 |

## Schema compatibility

The schemas form a public contract. A CI gate compares an OpenAPI projection of the current
schema against the latest released `v1` baseline and fails the check on any backward-incompatible
change. The gate enforces compatibility in **both directions**: it is consumer-safe (a response
may not drop a property or a guarantee that existing readers depend on) and producer-safe (a request
may not add a new requirement that existing writers cannot satisfy).

Run the check locally before opening a PR:

```
make breaking-check
```

This generates the OpenAPI projection, fetches the latest `v1` release as the baseline, and reports
any breaking changes with their [oasdiff](https://github.com/oasdiff/oasdiff) check IDs.

### Projection directives

The `cue2openapi` projection reads its Gemara-specific metadata from `@gemara(...)` attributes:

| Directive | Scope | OpenAPI output |
|:----------|:------|:---------------|
| `@gemara(status="stable")` | File | `x-status` on its definitions |
| `@gemara(format="date-time")` | Definition | `format` |
| `@gemara(default=false)` | Field with the same CUE default | `default`, and the field is optional on the wire |

Allowed status values are `experimental`, `stable`, and `deprecated`. A default directive must match
the CUE default so the validation and wire contracts cannot diverge. Keep CUE doc comments as the
source for descriptions and CUE constraints such as `time.Format` as the source for validation; these
are projected only where the upstream encoder cannot represent them.

A cross-field `if` or `for` that the encoder can't translate is listed under `x-rules` on its
definition's schema, using the `//` comment directly above it (or above the hidden `_` field it is
the value of). Generation fails if an outermost `if` or `for` has no such comment. A rule nested
inside one is covered by that comment and isn't listed on its own, so when you add a nested rule,
extend the outer comment to describe it.

A field whose value refers to another regular field of the same definition, such as
`requirement: "reference-id": (control."reference-id")`, ties the two values together, which
OpenAPI can't express: the reference is projected as the other field's type only. It is listed
under `x-rules` the same way, using the `//` comment directly above the field that holds it (for
`a: b: c`, above `a`), and generation fails without one. That comment is also the field's
description.

### Making an intentional breaking change

Sometimes a breaking change is deliberate. There are exactly two sanctioned ways to introduce one:

1. **Bump the module major version to `@v2`.** A major bump establishes a new baseline lineage, so
   `v1` consumers are never silently broken. Use this when the breaking change is part of a broader,
   intentional evolution of the contract.
2. **Allowlist the specific change.** Use the baseline tag printed by `make breaking-check` to name
   the file at the repository root, for example `.oasdiff-allow.v1.6.0`. The check reads only
   the file for that tag. If the file is missing, no exceptions apply.
   Each entry is a schema-scoped `<check-id> <schema>` pair, one per line, so the
   exception applies only to that one schema. The check ID and schema are both printed for every
   reported change, so you can copy them straight from the output — e.g. a change reported as:

   ```
   ERR[request-property-enum-value-removed] ControlEvaluation: removed the enum value ...
   ```

   is allowlisted with:

   ```
   request-property-enum-value-removed ControlEvaluation
   ```

   This MUST be done in a reviewed PR, and the file MUST include a justification comment (lines
   beginning with `#`) explaining why the change is acceptable. Use this for narrowly scoped,
   well-understood exceptions. Each entry must match at least one breaking change against the
   current baseline. Remove any unused entries before merging.

   When a new release becomes the baseline, the previous file stops applying automatically.
   If your PR is still open, rerun `make breaking-check`. Move any exceptions your PR still
   needs, along with their justifications, to the file for the new baseline tag.

Do not work around the gate by any other means.

## Releases

Releases are automatically created when a PR is merged into `main` with the `release` label. To trigger a release:

1. Add the `release` label to your PR before merging
2. Merge the PR into `main`

The release workflow will automatically:
- Create a GitHub release with the appropriate version tag
- Generate release notes from the PR using release-drafter
- Publish the CUE module to the central registry
- Generate and attach release assets (`openapi.yaml` and `gemara-v1.schema.json`)
- Dispatch a `gemara-release` event to downstream consumer repositories

**Note:** Only PRs merged into `main` with the `release` label will trigger a release. Other labels (such as `breaking`, `feature`, or `vuln`) will not trigger releases.

### Release Assets and Downstream Notification

Each release generates and publishes schema projections from the CUE source of truth:
- `openapi.yaml`: OpenAPI 3.0.3 projection for API documentation and web reference generation.
- `gemara-v1.schema.json`: Draft 2020-12 JSON Schema projection for downstream language SDKs (e.g. `gemara-python`) and structural validation; `cue vet` remains the full check for cross-field, uniqueness, and reference rules that JSON Schema cannot express.

#### Downstream Repository Dispatch Contract

After all release assets are generated and uploaded, the release workflow dispatches a `gemara-release` event to designated downstream consumer repositories using GitHub App authentication:

- **Event Type:** `gemara-release`
- **Payload Schema:**
  ```json
  {
    "ref": "<released-tag>"
  }
  ```
- **Maintained Consumers:**
  - `website`: Consumes `openapi.yaml` to rebuild and publish schema reference documentation.
  - `gemara-python`: Planned consumer of `gemara-v1.schema.json` for Python SDK models and fixture validation. It does not yet subscribe to `gemara-release`; its models use a vendored schema.

Downstream repositories can subscribe to this event by adding an `on: repository_dispatch` trigger (note: `gemara-python` does not yet subscribe to `gemara-release`):
```yaml
on:
  repository_dispatch:
    types: [gemara-release]
```
