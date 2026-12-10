# Multiguard decisions log (R7 and related work)

What we did for the Multiguard graduation project, where it is, and what we decided. Newest entries at the bottom. Written 10 Dec 2026, last updated 10 Dec 2026. Nothing here is committed or pushed.

## Where things are

| What | Location |
|---|---|
| Notes, protocol, specs | This folder (`experiment-notes/` in the yzma clone, excluded from yzma's git) |
| R7 evaluation protocol | [07-r7-evaluation-protocol.md](07-r7-evaluation-protocol.md) |
| Go JSON study summary | [06-json-study-summary.md](06-json-study-summary.md) |
| Multiguard spec v0 | [r7/specs/multiguard-backend.project.md](r7/specs/multiguard-backend.project.md) |
| Frege spec v0 and rule evidence (internal) | `r7/private/` (git-ignored) |
| Backend changes | `~/Documents/multiguard/multiguard-backend`, branch `feature/local-model-structured-output`, local only |
| Worktree of that branch | `~/r7/backend-r7` |
| Pilot data and results (contains Frege-derived data, internal) | `~/r7/pilot/` |
| GPU server | GCP VM `kronk`, NVIDIA L4 24 GB, Kronk on port 11435 (reach it with an SSH tunnel) |
| On-prem server | Offered by the team lead, being set up (entry 15) |
| Go JSON study files | server `~/go-json-tuner`, archive on the laptop `~/qlora-archive` |

---

## 1. The Go JSON QLoRA study is the R7 pilot and blueprint

**Date:** 16 to 22 Nov 2026

**What we did:** Trained small models with QLoRA on one L4 to answer Go coding problems in a strict JSON format. Teacher and self-distilled data, only answers that passed `go test`, evaluated on 154 held-out problems.

**Results:** The 7B went from 0% to 100% valid JSON with no loss of skill (74.0% to 75.3% tests, within noise), trained in 5 minutes. A grammar alone also gives the format but is 6 to 8x slower. Model size decides skill (1.5B 44%, 7B 74%, 14B 81%).

**Decision:** Use this study as proof that the pipeline works and as the blueprint for future training. It proves adapters teach format and behavior cheaply. It does not prove they add knowledge, which is the open question for R7.

## 2. The Go JSON adapters are not plugged into Multiguard

**Date:** 22 Nov 2026

**Decision:** Do not integrate the trained adapters. They write Go functions in `{code, explanation}` form, while Multiguard reviews diffs and returns `{"findings": [...]}`. R7 needs its own adapter. What carries over is the method, the tooling and the lessons.

**Parked for later:** an "intent vs implementation" check (does a function do what its comment says), using the study's test-labeled answers as training data.

## 3. Multiguard comes first

**Date:** 22 Nov 2026

**Decision:** Multiguard progress for the supervisors is the priority. The team lead's article waits. The JSON study conclusions stand on their own and do not wait for R7.

## 4. Local models are served with Kronk

**Date:** 19 to 22 Nov 2026

**Decision:** Serve open models with Kronk (OpenAI-compatible). Multiguard can switch to it with configuration only (`OPENAI_BASE_URL`, `OPENAI_MODEL_NAME`).

**Setup notes:** Kronk's CUDA 13 build needs `cuda-cudart-13-1` and `libcublas-13-1` from NVIDIA's repo. Without them Kronk silently runs on the CPU. Own GGUF files go in `~/.kronk/models/<provider>/<family>/`, then `kronk model index --local`.

## 5. The convention check can run on a self-hosted model

**Date:** 22 Nov 2026

**What we found:** The backend smoke test against the plain 7B on Kronk failed with `findings is required`. GenKit sent loose JSON mode and the model answered `{}`. Two causes in GenKit v1.11.0: `compat_oai.DefineModel` does not register the model, so the declared model options were never used, and without constrained support GenKit never sends a strict schema.

**What we changed** (branch `feature/local-model-structured-output`, commit `2f621ab`, not pushed):
- `genkit.New` registers the model itself
- New `OPENAI_CONSTRAINED_OUTPUT`, default `false`, so the hosted setup is unchanged. `true` sends a strict `json_schema`
- Prompt without stray tabs
- Smoke test uses `OPENAI_MODEL_NAME` and a real unified diff
- Entry 18 in the backend's own `DECISIONS.md`

**Decision:** Default stays `false`, because strict mode depends on the provider and OpenAI's strict mode needs every field required (`file` and `line` are not).

**For the backend audit:** the smoke test and the app read different env variables, the prompt had stray tabs, and the smoke test sent a whole file instead of a diff.

## 6. R7 evaluation protocol

**Date:** 22 Nov 2026, updated since

**Decision:** Compare three systems on the same production code path:
- **B0:** the current hosted API model (the baseline to match)
- **B1:** the untrained local 7B on Kronk
- **C1:** the same model with a QLoRA adapter for convention review

Golden set of 300 checks (120 seeded, 100 real annotated, 80 clean). A finding counts when file, rule and line (±3) match. Metrics: recall, precision, false positives per check, clean false alarms, false blocks, missed blocks, output failures, latency, cost per 1,000 checks. Paired tests (McNemar, Wilcoxon) and bootstrap intervals. Adoption margins are fixed before any test run.

**Gap found:** the backend has no accept or dismiss flow for convention findings, so labels come from seeding and annotation for now.

## 7. Frege repositories: commits only

**Date:** 22 Nov 2026

**Decision:** The company allows the use of Frege commits only. We use commit diffs, never full repository snapshots. Everything derived from Frege (checks, training data, adapters) stays internal and out of public repositories and the article.

**Still open:** may Frege diffs be sent to the hosted B0 provider.

## 8. B0 waits for budget

**Date:** 22 Nov 2026

**Decision:** There is no API budget until next month. Everything except B0 runs on our own GPU server first. The B0 run is expected to be about 2 to 3 million input tokens.

## 9. Convention specs v0

**Date:** 22 to 24 Nov 2026

**What we did:** Wrote `project.md` specs from patterns measured in the code: 11 rules for multiguard-backend (MG-01 to MG-11) and 12 for frege-backend (FRG-01 to FRG-12). Each rule is followed by most of the code, visible in a diff alone, and can be seeded mechanically.

**Decisions:**
- Each spec asks the model to use the rule IDs, so scoring is automatic without changing the prompt
- Test files (`_test.go`) are out of scope
- The specs are **v0**: used for pilots while the team decides its policies. v0 results are pilot results only
- Freeze policy: team review, trial on a development split, then freeze as v1 before any test run. A later change makes a new version, and every system is rerun on it. Rules are never changed because a system scores badly

## 10. Evaluation harness `r7eval`

**Date:** 24 Nov to 6 Dec 2026

**What we did** (same branch, not pushed): a command `cmd/r7eval` in the backend.
- `build` (commit `4ea08f0`): turns commits into checks with the worker's own collector
- `run`: sends checks through the real GenKit flow and the worker's own validation, records findings, failures, latency and tokens
- `seed` (commit `cb7dc52`): injects one known violation by rewriting one added line, so the gold label is exact
- `score` (commits `4ea08f0`, `3de196b`): recall, false positives, false blocks and more, overall, per source, per kind and per rule

**Decision:** Reuse production logic through small exported wrappers instead of copying it. A check where any finding fails validation counts as failed, as in production.

## 11. A spec describes one period of a codebase

**Date:** 24 Nov 2026

**What we found:** Frege moved to its current `core/` layout on 21 Oct 2026. Earlier commits do not use the helpers the spec describes.

**Decision:** Golden checks, training data and the spec must come from the same period. For Frege, the train/test split date must be after 21 Oct 2026. Pilot pool: Multiguard commits up to 1 Oct, Frege commits 21 Oct to 5 Nov. Later commits are kept for the real golden set.

## 12. Server incident: driver mismatch and context window

**Date:** 6 Dec 2026

**What happened:** Automatic updates upgraded the NVIDIA driver packages on 4 Dec without a reboot. Kronk, restarted on 5 Dec, silently ran on the CPU and gave the 7B only a 4,096-token context.

**What we did:** Rebooted the VM. Gave the 7B a fixed `context-window: 32768` and `nseq-max: 1` in `~/.kronk/models/model_config.yaml` (backup `model_config.yaml.bak-2026-12-06`).

**Suggested, not done:** hold the NVIDIA packages (`apt-mark hold`) so driver updates only happen with a planned reboot.

## 13. Pilot 1: the untrained 7B cannot do the task

**Date:** 6 Dec 2026

**Setup:** B1 (Qwen2.5-Coder-7B) on 53 seeded checks over 18 rules, spec v0, both output modes.

| | Loose JSON mode | Strict schema |
|---|---|---|
| Recall | 0% | 0% |
| Right rule named anywhere | 2% | 8% |
| Failed checks | 38% | 9% |
| Findings with file and line | all | none |
| Checks with a false strict finding | 9% | 28% |

**What it means:** Loose mode often breaks production validation and loses the whole check. Strict mode never fails but drops locations, because `file` and `line` are optional in the schema, and invents blocking findings. Two checks under the 30,000 estimated-token budget were about 33,600 real tokens, above the model's context.

**Ideas from it:** make `file` and `line` required in the output schema. Build C1 training data from seeded checks, with no teacher model needed.

## 14. Next direction: measure stronger open models before training

**Date:** 6 Dec 2026, proposed, not started

**Proposal:** No open model trained for convention review exists. Treat the next step as model selection: run stronger open models through the same pilot with `r7eval`, choose by recall, false blocks and speed, and train only the best one if it still needs it. Candidates: Gemma 4 26B-A4B and Qwen2.5-Coder-14B (already on the server), then Qwen3-Coder-30B-A3B and a Qwen 27B model (download needed).

**Update 10 Dec 2026:** Started with Gemma 4 26B-A4B and Qwen2.5-Coder-14B. Rule for this step: no pushes, and no changes on the GCP server by Claude. Server changes are done by Asila from printed commands.

## 15. Resources for model selection, and an on-prem server

**Date:** 10 Dec 2026

**What we checked on the GCP server:**
- Disk: 30 GB free of 193 GB (85% used). On 22 Nov there were 97 GB free, so about 67 GB was used since, probably by the Gemma models added to Kronk. Not yet checked where it went
- RAM: 24 GB available of 31 GB. Enough
- GPU memory: not checked yet (`nvidia-smi`, `kronk model ps` still to run)

**Memory estimates per model at a 32k context, one model at a time on the 24 GB L4:**

| Model | Weights | KV cache at 32k | Total, about |
|---|---|---|---|
| Qwen2.5-Coder-7B | 4.7 GB | ~2 GB | 6.9 GB (measured) |
| Qwen2.5-Coder-14B | ~9 GB | ~3 to 6 GB | 13 to 16 GB |
| Gemma 4 26B-A4B | ~14 to 15 GB | ~2 to 5 GB | 17 to 20 GB |

Each fits alone. They do not fit together, which is fine because runs are sequential and Kronk unloads idle models. If Gemma is too tight, use a smaller context (24k) or an 8-bit KV cache.

**Decisions:**
- Register the 14B in Kronk with a hard link (`ln`) instead of a copy, so it uses no extra disk
- Before running, give both models a fixed `context-window: 32768` and `nseq-max: 1` in Kronk's config, as for the 7B
- The team lead offered an on-prem server. Asila is setting up remote access first (SSH key, `onprem` entry in `~/.ssh/config`). Once connected, check its GPU, memory, disk and OS. If it has a GPU with 40 GB or more, the larger 27B to 35B models fit comfortably

**Status:** Model selection is paused until the on-prem server is configured and checked. The GCP server can still run Gemma and the 14B if needed.

---

## Open decisions

1. Which hosted model and provider is B0, and whether Frege diffs may be sent to it
2. Second annotator for real checks
3. Train/test split date (after 21 Oct 2026 for Frege)
4. Adoption margins (draft: recall no more than 5 points below B0)
5. Team review of spec rules, severities and modes, then freeze v1
6. How to handle checks larger than the local model's context
7. Whether to make `file` and `line` required in the backend output schema
8. Whether to hold the NVIDIA driver packages on the server
9. ~~Go ahead for model selection (entry 14)~~ Started 10 Dec with Gemma 4 26B-A4B and Qwen2.5-Coder-14B, paused for the on-prem server
10. Which server runs model selection: GCP L4 or the on-prem server (entry 15)
11. Where the 67 GB of disk on the GCP server went, and whether to clean it up

## Housekeeping

- The backend checkout is currently on someone else's branch (`ci/pin-deploy-host-keys`). Our work is safe on `feature/local-model-structured-output`
- `dev` has moved ahead (PR #56), so our branch needs to be updated onto `dev` before any pull request
- Nothing from this work is pushed
