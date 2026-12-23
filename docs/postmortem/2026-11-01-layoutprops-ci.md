# Fresh-checkout CI failed to resolve `LayoutProps`

## 1. Summary

On 1 November 2026, the first quality check for PR #1 failed during frontend type checking because the clean GitHub Actions checkout lacked Next.js generated route types. The same check had passed locally with generated files already present. Commit `bb94186` made type generation part of the type-check command, and the next CI run passed. [Original incident note](../../AI-LOG.md#2026-11-01-9--incident-ci-caught-a-works-on-my-machine-typecheck) · [Fix](https://github.com/DoubleHo05/LeetCpp/commit/bb94186)

## 2. Impact

The confirmed impact was one failed `checks` run on PR #1, delaying the team's ability to merge it. The quality-check step first reported failure at 20:31:00 and passed at 20:42:01, a gap of 11 minutes and 1 second. The PR merged at 21:00:32. The documented failure was in pre-merge CI and affected zero student marks. [Failed job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092/job/124862846351) · [Passing job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512/job/124865530657) · [PR #1](https://github.com/DoubleHo05/LeetCpp/pull/1)

## 3. Timeline

All times are on 1 November 2026 in ICT (UTC+07:00). CI times refer to the recorded step start or completion, and the fix time is the commit timestamp.

| Time (ICT) | Event and evidence |
| --- | --- |
| 20:30:38 | The clean checkout begins the `Run every quality check` step at `b0bb518`. [Failed job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092/job/124862846351) |
| 20:31:00 | The step finishes with failure. The recorded error is `app/layout.tsx(20,50): error TS2304: Cannot find name 'LayoutProps'`. [Failed job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092/job/124862846351) · [Original incident note](../../AI-LOG.md#2026-11-01-9--incident-ci-caught-a-works-on-my-machine-typecheck) |
| 20:41:10 | Commit `bb94186` adds `next typegen` before the TypeScript check. [Commit diff](https://github.com/DoubleHo05/LeetCpp/commit/bb94186) |
| 20:42:01 | The quality-check step passes on the fixed commit in a fresh GitHub Actions checkout. [Passing job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512/job/124865530657) |
| 21:00:32 | PR #1 merges after the check passes. [PR #1](https://github.com/DoubleHo05/LeetCpp/pull/1) · [Merge commit](https://github.com/DoubleHo05/LeetCpp/commit/bbfdd51bfa0ce1ab8c9e8f395095c4f1414cda4b) |

## 4. Detection

GitHub Actions surfaced the failure in `make check` within 22 seconds of the failing step starting. The record gives the time CI reported the error. The time a maintainer first read it is unknown. A PA05 submission-latency alert would not detect a pre-merge type-check failure. The current `checks` job still runs `make check` after checkout and catches this class of regression. [Failed job](https://github.com/DoubleHo05/LeetCpp/actions/runs/41311559092/job/124862846351) · [Current CI workflow](../../.github/workflows/ci.yml)

## 5. Root cause

The root layout used the global type `LayoutProps<"/">`, which Next.js generates under `.next/types`. The frontend `typecheck` script ran `tsc --noEmit` directly. Previous Next.js runs had already generated the types in the local checkout, so the type check passed there. The fresh runner had no generated types and no preceding generation step, so TypeScript reported the name as undefined. [Layout at the failing commit](https://github.com/DoubleHo05/LeetCpp/blob/b0bb518/frontend/app/layout.tsx) · [Type-check script diff](https://github.com/DoubleHo05/LeetCpp/commit/bb94186) · [Original incident note](../../AI-LOG.md#2026-11-01-9--incident-ci-caught-a-works-on-my-machine-typecheck)

## 6. Fix

Commit `bb94186` changed the frontend command to `next typegen && tsc --noEmit`. The command now generates the required types each time and stops if generation fails. The team recorded a clean local check after clearing generated output, and the CI run on the exact fix commit passed `make check`. [Fix](https://github.com/DoubleHo05/LeetCpp/commit/bb94186) · [Local verification note](../../AI-LOG.md#2026-11-01-9--incident-ci-caught-a-works-on-my-machine-typecheck) · [Passing CI run](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512)

## 7. Follow-up

| Action | Owner | Status |
| --- | --- | --- |
| Make Next.js type generation part of the standard frontend type check so both local and CI checks exercise it. | Frontend maintainer | Done in [`bb94186`](https://github.com/DoubleHo05/LeetCpp/commit/bb94186) and verified by the [passing CI run](https://github.com/DoubleHo05/LeetCpp/actions/runs/41312466512). |
| Run the full quality check from a clean checkout after changes to Next.js or TypeScript configuration, and attach that CI run to the PR before merge. | PR author and reviewer | Ongoing. The [CI workflow](../../.github/workflows/ci.yml) already runs the check from a fresh checkout. |
