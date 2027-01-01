---
name: goa-release
description: Prepare, publish, verify, and announce Goa v3 releases. Use when the user asks to release Goa, prepare a Goa release, bump the Goa version, or run make release.
---

# Goa Release

Use this skill only from the Goa repository. A stable release and an opt-in preview are separate
workflows. `make release` pushes branches and tags for Goa, examples, and plugins. A preview tags
Goa alone from a reviewed feature branch. Do not run either publishing command unless the user
explicitly approves that exact release. When asking for stable release approval, include the four
announcement destinations below so one approval covers the release and its posts. Follow any
limits the maintainer sets on what to publish.

## Release Contract

- Goa major version is always `3`. Never increment `MAJOR`; if it is not `3`, stop and ask.
- Resolve the target version before making dependency-update commits in any repository. The agent
  should pick the version from the changes, explain the reasoning, and get confirmation before
  editing files or running dependency updates.
- Apply semver within v3:
  - Patch release: increment `BUILD`.
  - Minor release: increment `MINOR` and reset `BUILD=0`.
- An opt-in preview uses `v3.MINOR.BUILD-preview.NUMBER`. Its version is a testing label, not a
  promise of the final stable minor version. The major version remains 3.
- The preparation commit message must be exactly `Prepare v3.x.y`, where `x` is `MINOR` and `y`
  is `BUILD`.
- The preview preparation commit message must be exactly `Prepare v3.x.y-preview.n`.
- Keep the working trees clean between phases. Never discard local changes unless the user
  explicitly approves it.
- Do not push preparation commits manually. `make release-goa` runs `git pull origin <branch>` in
  examples and plugins; local-ahead preparation commits are fine as long as `origin` is not ahead.
  Later, `make release-examples` and `make release-plugins` push those preparation commits together
  with the release commits and tags.

## Version Selection

Determine the target version before changing any repository:

1. Read `MAJOR`, `MINOR`, and `BUILD` from the Goa `Makefile`.
2. Confirm `MAJOR=3`.
3. Inspect the commits and merged PRs since the previous release tag.
4. Pick the semver bump:
   - Minor when the release includes a user-visible feature, new DSL/runtime capability, or
     backward-compatible public API addition.
   - Patch when the release only includes fixes, dependency updates, docs, tests, or internal
     maintenance.
5. Tell the user the selected target version and the specific changes that justify it, then ask for
   confirmation. If the user supplied an explicit version, validate it against the same reasoning and
   call out any mismatch before continuing.
6. Use the exact confirmed target version for every preparation commit, tag check, and release
   command.

## Preview Release Contract

Use this workflow only when the confirmed version ends in `-preview.N`.

- Work from the reviewed feature branch. Do not switch to or move the stable `v3` branch.
- Publish Goa only. Do not update, tag, or push the examples and plugins repositories.
- Keep the stable README badge and stable `@latest` installation instructions unchanged.
- Make the preview public only after the upgrade guide describes every known source, design, wire,
  deployment, and rollback effect in plain English.
- Treat `prepare-preview` and `release-preview` as separate approval points. The first creates the
  version commit. The second creates and pushes the public tag.
- Never run `make release` with `PREVIEW_NUMBER` set. That target is the stable multi-repository
  release and deliberately rejects preview versions.

### Prepare a preview

1. Confirm the complete version, such as `v3.31.0-preview.1`.
2. Fetch `origin`, verify the feature branch contains the latest stable branch, and verify the
   working tree is clean. Preserve and report any existing local changes.
3. Verify the exact preview tag is absent locally and on `origin`.
4. Read `UPGRADING.md` against the current diff. Confirm it tells application and plugin authors
   how to install, regenerate, migrate, deploy, roll back, and report a problem.
5. Run:

   ```bash
   make prepare-preview MINOR=31 BUILD=0 PREVIEW_NUMBER=1
   ```

   The target runs the full preflight, updates the Makefile version and `pkg/version.go`, verifies
   the command reports the preview version, and creates the exact preparation commit. It does not
   create or push a tag.

6. Push the feature branch through the normal review workflow and wait for every required check.
7. Review the complete diff and GitHub release notes one final time.

### Publish a preview

1. Inventory the current branch, commit, local tag, and remote branch and tag.
2. Get explicit maintainer approval to publish the exact preview tag.
3. Run `make release-preview` and watch it until it exits. The target reruns the full preflight,
   verifies the current commit is already on the same remote feature branch, creates the tag, and
   pushes only the tag.
4. If the command fails after creating the local tag, inspect local and remote state before any
   rerun. Never delete a public tag or force-push without an approved recovery plan.
5. Create a GitHub release for the tag with `--prerelease`. Link `UPGRADING.md`, describe the
   preview as opt-in, and explain that the final stable minor version follows compatibility review.
6. Verify the Go proxy resolves the exact preview version and that `@latest` still resolves the
   current stable release.

## Required Repositories

Before release, verify these repositories exist, are on the expected branches, are clean, and are
in sync with their upstreams:

- Goa: current repository, expected branch `v3`.
- Examples: `$(go env GOPATH)/src/goa.design/examples`, expected branch `main`.
- Plugins: `$(go env GOPATH)/src/goa.design/plugins`, expected branch `v3`.

For each repository:

1. Run `git status --porcelain` and stop if there are uncommitted changes.
2. Verify the current branch is the expected branch. If not, ask before switching branches.
3. Run `git fetch origin`.
4. Verify `git rev-list --left-right --count @{u}...HEAD` reports `0 0`. If behind, run
   `git pull --ff-only`. If ahead or diverged, stop and ask.
5. Verify the target tag does not already exist locally or on `origin`.

## Preparation Workflow

1. In the Goa repository, read `UPGRADING.md` against the diff since the previous release tag.
   Retitle it to the target version, replace every `(unreleased)` section marker with a
   `v3.x.y:` heading, add a `v3.x.y: upgrade order and rollback` summary when the range needs
   one, update the installation commands and the official plugins version to the target, and fix
   the README links and paragraph that describe the current release. Merge those edits through a
   normal pull request before creating any preparation commit; `make release` does not update
   this guide.
2. In the Goa repository, run `make`. Fix failures before continuing.
3. In the Goa repository, run:

   ```bash
   go get -u -v ./...
   go mod tidy
   (cd jsonrpc/integration_tests && go get -u -v ./... && go mod tidy)
   make
   ```

   The JSON-RPC integration tests are a nested Go module; update and tidy it before rerunning
   `make` so `integration-test` does not fail on stale module metadata. `go get` should only update
   `go.mod` and `go.sum`. Verify root `go.mod` and `jsonrpc/integration_tests/go.mod` keep Goa's
   intended `go` directive with no `toolchain` directive (`make release-goa` enforces this before
   tagging). If other files changed in any repository, review why before committing.

4. In the examples repository, run:

   ```bash
   go list -m -f '{{if .Main}}{{.Dir}}{{end}}' all | while IFS= read -r mod; do
     [ -n "$mod" ] && (cd "$mod" && go get -u -v ./... && go mod tidy)
   done
   make
   ```

   The examples repository has no root `go.mod`; each example listed in `go.work` owns its own
   module. Update and tidy every example module before running `make`. During a release that lowers
   Goa's `go` directive, companion repositories still pin the previous Goa tag until `make release`
   runs (so use a toolchain that satisfies the previous Goa tag during preparation), and ensure
   `go get -u` does not pull in dependencies—especially `goa.design/examples/basic` in
   `tracing/go.mod` from a prior higher-Go release—that require a Go version newer than Goa's
   target `go` directive. If Goa's supported Go versions in `.github/workflows/test.yml` changed
   since the previous release, update `examples/.github/workflows/ci.yaml` to match (it is pushed
   together with the release commit). Because `go mod tidy` never lowers an existing `go` directive,
   `make release-examples` sets every example `go.mod` and `go.work` to Goa's `go` version (without
   a `toolchain` line) and tidies with `-go=<version>` before running `make`, then verifies every
   `go.mod` and `go.work` still matches before committing and tagging. If files changed, commit them
   with `Prepare v3.x.y`. Do not push; `make release-examples` pushes the branch.

5. In the plugins repository, run:

   ```bash
   go get -u -v ./...
   go mod tidy
   make
   ```

   The plugins repository also contains nested `testing/examples/*` modules and `go.work` files
   (`testing/examples/{calculator,httpgrpc,jsonrpc}/{go.mod,go.work}`); if a dependency update
   raises the root `go` directive during preparation, update those nested modules and workspaces
   before running `make`. During a release that lowers Goa's `go` directive, ensure `go get -u`
   does not pull in non-Goa dependencies requiring a Go version newer than Goa's target `go`
   directive. If Goa's supported Go versions in `.github/workflows/test.yml` changed since the
   previous release, update `plugins/.github/workflows/ci.yml` to match (it is pushed together with
   the release commit). `make release-plugins` updates the root and nested `go.mod` files and every
   `go.work` file (`testing/examples/*/go.work`) to Goa's `go` version (without a `toolchain` line),
   tidies root before nested modules with `-go=<version>` before running `make`, and verifies every
   `go.mod` and `go.work` still matches before committing and tagging. If files changed, commit them
   with `Prepare v3.x.y`. Do not push; `make release-plugins` pushes the branch.

6. In the Goa repository, edit only `MINOR`, `BUILD`, and the preview marker in `Makefile` for the
   target version. Leave `MAJOR=3`. For a stable release, `PREVIEW_NUMBER` must be empty. The stable
   release target clears the suffix in `pkg/version.go`; do not edit that generated version value
   by hand.
7. If Goa files changed from dependency updates or the version bump, commit them with
   `Prepare v3.x.y`.
8. Re-check all three repositories are clean. They may be ahead of upstream by their preparation
   commits; that is expected because `make release` pushes them.

## Final Pre-Release Check

`make release` runs its own clean checks and release preflight, but those checks happen inside a
command that can create commits, tags, and pushes. Before running it:

1. In all three repositories, run `git fetch origin`.
2. Verify `git status --porcelain` is empty.
3. Verify upstream is not ahead: the first number from
   `git rev-list --left-right --count @{u}...HEAD` must be `0`. Local-ahead preparation commits are
   expected.
4. Do not push the local-ahead preparation commits. `make release` will push them together with the
   release commits.
5. Reconfirm the target version and that the target tag is absent locally and on `origin` in all
   three repositories.

## Run And Babysit Release

1. From the Goa repository, run `make release`.
2. Watch the command until it exits. Track which phase is running: `release-goa` (including
   `warm-proxy`, which waits for `gopkg.in` to expose the new tag and warms `proxy.golang.org` and
   `sum.golang.org` by commit hash before querying the tag), `release-examples`, or
   `release-plugins`.
3. If it fails, stop and inspect the failing repository before rerunning anything. Do not blindly
   rerun the whole release after a tag or push may have succeeded.
4. Before any rerun, inventory local and remote branches and tags for `v3.x.y` in all three
   repositories. Never recreate an existing tag, delete a public tag, or force-push unless the user
   explicitly approves the recovery plan.
5. Fix the root cause, verify the affected repository is in the expected state, then rerun the
   narrowest safe target or command.
6. When release completes, verify the released `go.mod` and `go.work` files in all three
   repositories kept the expected `go` directive and report the released version and the branch/tag
   pushes that succeeded.

## GitHub Release Notes

After `make release` succeeds, create GitHub release notes for the Goa tag.

1. Gather the final commit/PR list from the previous Goa tag to the new tag. Include merged PR
   numbers, titles, authors, and any notable dependency or downstream examples/plugins release work.
2. Identify every human contributor in that range from commit authors and PR authors. Do not miss
   contributors whose commits were merged by someone else. Exclude bots from the thank-you list
   unless their work is directly meaningful to users.
3. Write notes that are clear and useful to someone who does not know Goa internals:
   - Start with a short plain-language summary of why the release matters.
   - Use sections only when the amount of change justifies them, such as `Highlights`, `Fixes`,
     `Dependencies`, `Upgrade Notes`, and `Contributors`.
   - Explain user impact before implementation detail. Avoid raw commit-log dumps.
   - Include upgrade notes only for actions users may need to take.
   - Thank every contributor by name or handle.
4. Create or update the GitHub release for `v3.x.y` with the final notes. Do not mention agent or AI
   tooling in public release notes.

## Announcements

For a stable release, publish the announcements as the final step of the approved release. First
verify the Goa, examples, and plugins tags are on their expected remotes, the public Go module
proxy resolves the Goa tag to the release commit, and the public GitHub release for that exact
tag is live with the final notes. Announce a preview only when the maintainer requests it and
its GitHub prerelease and module proxy checks pass. Identify it as an opt-in preview in every
post.

Write each announcement from the published notes. Include the exact version and the GitHub
release permalink. Make the news exciting and delightful by showing what the release helps users
do. Read links and account mentions in the composer before sending.

End the Bluesky and X posts with two or three hashtags: `#golang`, `#goa`, and at most one topic
the release is about, such as `#grpc`. Before sending, check the complete post, including its
link and hashtags, against the length limit. Correcting a published post can mean deleting it and
posting again. Slack and Substack posts do not need hashtags.

In Slack, bold text and inline code must appear formatted, with no stray `*` or backtick
characters. In the web app, check this in the composer before sending. With a publishing tool,
use the formatting syntax from its documentation. In both cases, check the posted message too.

Voice rules:

- Lead with the most concrete user payoff.
- Use warm, crisp language with one or two memorable details from the release.
- Avoid empty hype, forced jokes, excessive exclamation marks, launch cliches, and insider-only
  wording.
- Keep contributor thanks visible and sincere.

| Destination | What to publish |
| --- | --- |
| [Gophers Slack #goa](https://gophers.slack.com/messages/goa) | Write 2–4 short paragraphs or bullets. Sound like a maintainer sharing good news with the community. Lead with the most useful user-facing change, include any action users need to take, and thank contributors. |
| [Goa on Bluesky](https://bsky.app/profile/goadesign.bsky.social) | Write one post within 300 graphemes. Include one concrete highlight and make the line polished enough to repost. |
| [Goa on X](https://x.com/goadesign) | Write one standard post with the main highlight. Check the 280-character limit in the composer. |
| [Goa Design on Substack](https://substack.com/@goadesign) | Publish a public Note using [Create → Note](https://support.substack.com/hc/en-us/articles/14564821756308-Getting-started-on-Substack-Notes). Start with a friendly opening line and briefly explain Goa for newcomers. Show what the release helps readers do, include any upgrade guidance, and thank contributors. Keep the Note proportional to the release size. |

Use an authenticated publishing tool when available or the signed-in web app. Check the workspace
and channel in Slack, and the active Goa account in each social app. Before sending to each
destination, check for an announcement with the exact tag or release link. Reuse its permalink
if it already exists. After sending, open the post and record its permalink. If sending times
out, check the channel or profile for the post before retrying. Continue with the other
destinations if one is blocked, then report the verified links and the specific blocker for any
remaining destination. Resume only the missing announcements.
