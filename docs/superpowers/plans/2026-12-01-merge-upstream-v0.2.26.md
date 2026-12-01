# Merge upstream v0.2.26 implementation plan

> **For agentic workers:** Use superpowers:executing-plans to execute this integration in the current session. The user has requested the merge; proceed through verification and integrate the tested result into local main.

**Goal:** Merge official upstream tag `v0.2.26` (`9494105c7e350937a61bd78b3f913a5a10867f58`) into local main while preserving existing product customizations and the current local administrator database.

**Architecture:** Perform a two-parent Git merge from `0c94d2434ce55a8789180332cf741c19f746179a` in the isolated `merge-v0226` worktree. Resolve conflicts using both sides' behavior and tests, retain the verified domestic CNY catalog, and fast-forward local main only after successful verification. The user additionally authorized deployment to server 15 after validation.

**Tech stack:** Go 1.27.4, Vue 3, TypeScript, Vite, Vitest, local PostgreSQL isolated test schemas.

## Task 1: Freeze and inspect the release

- [x] Fetch only the official `v0.2.26` tag and record its commit and published release notes.
- [x] Confirm primary main has no tracked edits and preserve its untracked files, local configuration, installation marker, and database.
- [x] Create a managed worktree from the exact current main and use branch `codex/merge-upstream-v0.2.26`.
- [x] Record the administrator password fingerprint and existing domestic pricing records as invariants in `E:/workspace/agent/sub2api/.dev/merge-v0226-20261201` without recording any plaintext password.

## Task 2: Integrate upstream and resolve actual conflicts

- [x] Run `git merge --no-ff --no-commit v0.2.26` in the isolated worktree.
- [x] Resolve `backend/cmd/server/wire_gen.go` so local providers and upstream account usage/proxy changes are all wired with the current constructors.
- [x] Resolve `backend/internal/handler/dto/mappers_usage_test.go` and `frontend/src/views/admin/__tests__/UsageView.spec.ts` by retaining both local billing/usage assertions and upstream response-model/username assertions.
- [x] Resolve `backend/internal/service/grok_free_quota_gate_test.go` using upstream synchronization while preserving local private-cache isolation.
- [x] Resolve `backend/internal/service/openai_compact_sse_keepalive.go` to preserve local streaming behavior while accepting upstream memory-lifetime and compact-failure model improvements; run both test families.
- [x] Set `backend/cmd/server/VERSION` to `0.2.26`, because the published tag still embeds `0.2.25`.
- [x] Preserve all preexisting domestic CNY entries. For new `k3.1-pro` and `k3.1-pro-highspeed` pricing aliases, use the already verified matching `kimi-` CNY records, including officially charged 5m/1h cache creation. Adapt upstream pricing tests to verify alias billing and remote override currency semantics.
- [x] Review automatic merges in Grok group policy settings, model plaza, pricing, gateway protocols, and usage DTOs for lost local behavior.

## Task 3: Verify the merged implementation

- [x] Use the existing dependency tree with matching package and lock files; do not replace it with a different pnpm version's install.
- [x] Run targeted Go unit tests for the five conflicts, Kimi pricing, Grok policies and protocol conversion; use `-tags unit -buildvcs=false -p 1` and local isolated PostgreSQL test schemas.
- [x] Run complete Go unit tests and vet after the focused suite succeeds; preserve JSON results and count failures/skips.
- [x] Run affected and critical frontend Vitest suites with one worker, then locale completeness, TypeScript and Vite production build.
- [x] Check `git diff --check`, absence of conflict markers, upstream tag ancestry, preservation of all preexisting domestic pricing records, and equality of the primary local administrator password fingerprint.

## Task 4: Complete and integrate

- [ ] Commit the verified two-parent merge with the release/version/pricing integration note.
- [ ] Confirm primary main is still the original commit with no tracked edits, then fast-forward it to the tested merge commit.
- [ ] Recheck the main branch and administrator/data invariants; save a merge receipt listing the immutable upstream/merge commits and actual validation results.
- [ ] Report the local integration and runtime/deployment state precisely. Keep the active worktree available while needed and archive it only after required artifacts are preserved.

## Task 5: Deploy the verified main to server 15

- [ ] Push the verified main commit without force and verify its full identity on origin and server 15.
- [ ] Use the trusted server-15 helper, verify the current runtime and all protected containers, and recheck the empty migration diff from the current runtime to the target.
- [ ] Create and fully validate fresh PostgreSQL, Redis, application/configuration, source bundle and previous-image recovery artifacts.
- [ ] Copy the complete sealed backup to `G:/backup/xenoai`, preserving every file size and SHA-256, and publish independent verification evidence.
- [ ] Build the exact immutable commit in an isolated server checkout; verify the image revision label and binary version `0.2.26`.
- [ ] Replace only the `sub2api` application container using the actual Compose inputs and `--no-deps --no-build --pull never`.
- [ ] Verify public/local health, setup state, unchanged pricing/configuration and current Grok policies, protected container identities/mounts, and the new version and frontend resources. Record a final receipt without deleting existing recovery material or hibernating the workstation.

## Verification evidence

- Frontend: 67 suites / 1,380 tests passed, plus locale completeness, TypeScript and Vite production build.
- Backend: complete unit package run, followed by full reruns of handler/routes/repository after fixture/environment corrections: 66 passed packages, 50 packages without applicable tests, 35,835 passing test/subtest events, 166 skipped. go vet and production binary build passed.
- Local constructor fixtures now include ChannelService. Gemini admission fixtures cover JS SDK before/after 1.32.0 and mixed header precedence; upstream runtime compatibility fix retained.
- Independent review found no remaining Important/Critical issues. All original 100 native CNY cards, local admin password fingerprint, config and installation marker verified unchanged.
- Raw logs and aggregate JSON retained privately under E:/workspace/agent/sub2api/.dev/merge-v0226-20261201.
