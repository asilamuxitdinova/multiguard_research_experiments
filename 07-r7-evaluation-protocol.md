# 07. R7 evaluation protocol (draft v0.1)

Multiguard, track R7. Draft of 22 Nov 2026, for the Iteration 1 deliverable "evaluation protocol". Items marked **[decide]** need agreement from the team or the supervisor before data collection starts. Everything else is the proposed default.

## 1. Question

From the proposal: can a small open model fine-tuned with QLoRA match the diff-only API baseline on convention findings, at a lower cost?

Success criterion (proposal): documented comparison on finding recall, false positives and cost per 1,000 checks. The tuned model is adopted only if quality is not lower.

The golden set built here is shared with R4 ("finding recall against the full-LLM baseline").

## 2. Systems compared

All systems run through the same code path as production: `reviewConventions` in `internal/worker/smoke.go`, the same prompt (`buildPrompt`), the same token budget, and the same `normalizeGenkitFindings` validation. Only `OPENAI_BASE_URL`, `OPENAI_MODEL_NAME` and `OPENAI_CONSTRAINED_OUTPUT` change.

| ID | System | Role |
|---|---|---|
| B0 | Current hosted API model behind `OPENAI_BASE_URL` | The baseline R7 must match **[decide: which model and provider]** |
| B1 | Qwen2.5-Coder-7B Q4_K_M on Kronk, untrained | Cheap local baseline, shows what training adds |
| C1 | Same 7B plus a QLoRA adapter trained for convention review | The candidate |

Each local system is run in both output modes (`OPENAI_CONSTRAINED_OUTPUT` false and true). The better mode on the development split is chosen before the test run, not after.

Optional, if time allows: the same pair at 14B (B1-14, C1-14).

## 3. Unit of evaluation

One check = one `project.md` specification plus the unified diffs of one commit, exactly as `source.Collector` produces them (added and modified reviewable files, diff against the parent).

Checks over the token budget (`CONVENTION_MAX_INPUT_TOKENS`, 30,000) are excluded from the golden set, because production skips them.

The budget counts estimated tokens (characters / 4). Real token counts were 20 to 25% higher in the pilot (12,429 estimated, 15,736 real). A check near the budget can reach about 37,000 real tokens, more than Qwen2.5-Coder-7B's 32,768-token context. **[decide]** Either cap golden checks at the local model's context and report how many production checks that excludes, or extend the context (YaRN) and test that it does not hurt quality. Local models are served with a fixed `context-window` in Kronk, so AutoTune cannot shrink it.

## 4. Golden set

### 4.1 Sources of diffs

| Source | Why |
|---|---|
| `multiguard-backend` history | Our own code, Go |
| Frege backend and dashboard history | Internal company code, Go and TypeScript; already mined for the JIT work. The company allows the use of commits only (22 Nov 2026) |
| gin and trpc history | Public Go and TypeScript code, safe to share |

Rules for Frege data:
- Only commit diffs are used, never full repository snapshots. This matches the unit of evaluation
- Seeded checks are derived from Frege commits but modified. Mention this when confirming with the company
- Frege diffs go to the hosted baseline (B0) only if the company allows sending them to that provider **[decide]**. Otherwise B0 is run on the public and Multiguard parts only, and results are reported per source
- Everything derived from Frege commits stays internal: golden checks, training data, and any adapter trained on them. None of it goes into a public repository or the article

### 4.2 Specifications

There is no labeled convention data today. Each source repository gets one `project.md` with 8 to 12 explicit, checkable rules, each with a stable ID (for example `CONV-03: HTTP handlers must not log request bodies`). Rules must be decidable from the diff alone. Specs are written before any model is run on the golden set and are not changed afterwards.

Drafts (22 Nov 2026), written from patterns measured in the code:
- `r7/specs/multiguard-backend.project.md`: 11 rules, MG-01 to MG-11
- `r7/private/frege-backend.project.md`: 12 rules, FRG-01 to FRG-12 (internal, git-ignored)
- `r7/private/rules.md`: evidence for each rule and the mutation used to seed it

Current status: the specs are **v0**, a working draft used for pilots while the team decides its policies (24 Nov 2026). v0 adds one line to both specs: test files (`_test.go`) are out of scope. Results measured with v0 are reported only as pilot results. Seeding, labeling, training data and runs are all built so they can be regenerated for v1.

Spec freeze and versioning:
- Specs are reviewed by the team, then tried on the development split with B1 and a second annotator. Unclear rules are reworded at this point
- Then they are frozen as v1, before the golden set is labeled and before any test run
- A later change creates a new version with date and reason in this protocol. All affected checks are re-labeled and **all** systems are rerun on the new version, so every reported number uses the same spec version
- Allowed reasons: a rule is ambiguous, cannot be decided from a diff, or is wrong about the codebase. Not allowed: a system scores badly on it
- Wording fixes that do not change meaning are logged but do not need a new version

Each spec says "Use the rule ID in findings". The spec is part of the prompt, so this makes rule matching automatic without changing `buildPrompt`.

### 4.3 Three kinds of checks

| Kind | How it is made | Label | Target count |
|---|---|---|---|
| Seeded | A real diff with one known violation injected, one rule per diff | Known by construction: rule, file, line | 120 |
| Real | Unmodified real commits | Annotated (4.4) | 100 |
| Clean | Real commits confirmed to have no violation | No findings | 80 |
| **Total** | | | **300** |

Seeded checks give exact positives. Real checks keep the set honest, because injected violations can be easier to spot. Clean checks measure false positives.

Size rationale: with about 150 gold findings, a recall estimate has a 95% interval of roughly ±8 points. Smaller sets cannot show a 5-point difference.

### 4.4 Annotation of real checks

- Two annotators label each real check independently against its spec: list of (rule ID, file, line)
- Agreement reported as Cohen's kappa on "check has a violation of rule X"
- Disagreements resolved by discussion; the resolved label is the gold label
- Annotators do not see any model output before labeling

**[decide: second annotator]**

### 4.5 Note on "accepted vs dismissed" labels

The proposal plans labels from findings that maintainers accept or dismiss. The backend has no dismissal flow for convention findings yet (acknowledgements exist only for OSV vulnerabilities). Until it does, the golden set uses seeded and annotated labels. Once dismissals are collected, they are reported as a separate real-world signal, not mixed into the golden set.

### 4.6 Splits and leakage

- The golden set is test only. No golden commit, and no commit within 7 days before a golden commit in the same repository, is used for training
- Temporal split: training data comes from commits before date T, the golden set from commits after T **[decide: T]**
- One public repository is held out completely, to report cross-project performance (proposal robustness requirement)
- A small development split (30 checks, same construction) is used to choose the output mode and tune nothing else

## 5. Matching model findings to gold findings

A model finding is a true positive when all three hold:
1. Same file
2. Same rule: `rule_id` equals the spec rule ID, or, when the model uses its own ID, an annotator judges the message to describe the same rule
3. Line within ±3 lines of the gold line. Findings with line 0 match on file and rule only, and are counted separately

Each gold finding can be matched at most once. Unmatched model findings are false positives. Unmatched gold findings are misses.

**[decide]** Add one sentence to `buildPrompt`: "Use the rule IDs from the specification." This would make rule matching automatic. If adopted, it applies to every system, and it is recorded as a decision before any run.

## 6. Metrics

Quality, per system:

| Metric | Definition |
|---|---|
| Finding recall | True positives / gold findings |
| Precision | True positives / all model findings |
| False positives per check | Mean over all checks |
| Clean-check false alarm rate | Share of clean checks with at least one finding |
| False blocks | Share of checks where a false positive has `mode: strict`. This would block a deploy wrongly, so it is reported on its own |
| Missed blocks | Gold violations marked blocking that the model missed or marked advisory |
| Output failures | Checks where the flow returned an error (invalid or wrong-shaped output). Production treats these as errored checks |

Cost and speed, per system:

| Metric | Definition |
|---|---|
| Tokens per check | Input and output tokens, from the API `usage` field |
| Latency | p50 and p95 seconds per check |
| Cost per 1,000 checks, API | Tokens times the provider's published price on the run date |
| Cost per 1,000 checks, local | Measured GPU wall time per check times the VM's hourly price (g2-standard-8 on-demand, price on the run date), at concurrency 1. Also reported at the best tested concurrency |

## 7. Statistical analysis

All comparisons are paired: every system sees the same checks.

| Comparison | Test |
|---|---|
| Recall, C1 vs B0 and C1 vs B1 | McNemar's test on gold findings (found by one system and not the other) |
| False positives per check | Wilcoxon signed-rank test, as listed in the proposal |
| All metrics | 95% bootstrap confidence intervals, 10,000 resamples of checks |

Significance level p < 0.05, as in the proposal.

Adoption rule, fixed now so it cannot be tuned later **[decide: margins]**:
- Non-inferior recall: the lower bound of the 95% interval for (C1 recall minus B0 recall) is above −5 points
- False positives per check not significantly higher than B0
- False blocks not higher than B0
- Cost per 1,000 checks lower than B0

## 8. Run procedure

- Local models: greedy decoding (temperature 0). One run per system
- API model: temperature 0, three runs, results reported as mean and spread, because hosted models are not fully deterministic
- A logging proxy records every request and response (`scripts/logproxy.py`)
- Recorded for every run: model name and file hash, adapter hash, Kronk version, GenKit version, backend commit, prompt text hash, date
- An evaluation harness feeds golden checks into the GenKit flow directly and stores results as JSONL. Scoring is a separate script, so results can be rescored without rerunning models

### Harness: `cmd/r7eval` in multiguard-backend

On the local branch `feature/local-model-structured-output` (commit 4ea08f0, not pushed). Three commands:

| Command | What it does |
|---|---|
| `r7eval build` | Checks out each commit in a temporary git worktree, collects the diffs with the worker's own `source.Collector`, skips checks with no reviewable changes or over the token budget, writes `checks.jsonl` |
| `r7eval run` | Reads the `OPENAI_*` settings with the production config loader, sends every check through the real `genkit` flow, validates findings with the worker's own normalization, records findings, failures, latency and token usage in `results.jsonl`. Resumes where it stopped |
| `r7eval score` | Matches findings to gold labels (section 5) and prints recall, precision, false positives per check, clean false alarms, false blocks, missed blocks and latency, overall and per kind and source |

Backend changes for it: `worker.EstimateConventionTokens` and `worker.NormalizeConventionFindings` expose the production logic, and `genkit.Service.OnUsage` reports token usage. Production behavior is unchanged.

A check counts as failed when the flow errors or any finding fails validation, because production then marks the whole check as errored. Its gold findings count as misses.

First trial (24 Nov 2026): `build` on `multiguard-backend` since 1 Sep 2026 scanned 51 commits and wrote 5 checks of 1,702 to 11,880 estimated tokens.

`run` with B1 (plain 7B on Kronk) on those 5 unlabeled checks, inspected by hand:

| | `OPENAI_CONSTRAINED_OUTPUT=false` | `true` |
|---|---|---|
| Failed checks | 1 of 5 (`{}` again, `findings is required`) | 0 |
| Findings | 7, all with file and line, rule IDs from the spec | 10, none with a file or line, the same 5 findings listed twice |
| Latency | 2.4 to 33.9 s | 1.5 to 47.4 s |
| Notable errors | MG-10 on `context.Background()` that was only in test files | MG-06 (strict) "uses exec.Command", but no added line contains `exec.Command`: a false block |

Token usage was recorded (2,200 to 14,200 input tokens per check).

What this tells us before any labels exist:
- The harness works end to end
- Unconstrained mode still fails on some larger inputs; constrained mode never fails but drops file and line, because the schema does not require them, and can invent strict findings
- The specs need two clarifications before freezing (the first is now in v0): whether test files are in scope (the collector sends `_test.go` files, and most `%v` and `context.Background()` lines were in tests), and whether MG-01 covers middleware outside `internal/httpapi` (the largest check added 7 `http.Error` calls in `internal/session` and `cmd/api`)

### Seeding: `r7eval seed` (commit cb7dc52)

Each mutation rewrites exactly one added line for one rule, so the diff stays valid and the gold rule, file and line are known. Mutations exist for 10 Multiguard rules and 10 Frege rules. Not seeded yet: MG-07 (no candidate lines in the pilot pool), MG-09, FRG-08 (no matches), FRG-10 and FRG-12 (they need lines deleted or new code). Three broken mutations (MG-05, MG-08, FRG-06) were found by inspecting one example per rule and fixed, with tests.

Pilot pool (24 Nov 2026):

| Source | Commit range | Commits | Checks | Seeded |
|---|---|---|---|---|
| multiguard-backend | up to 1 Oct 2026 | 80 | 64 | 26 (9 rules) |
| frege-backend | 21 Oct to 5 Nov 2026 | 141 | 126 | 27 (9 rules) |

**The Frege spec fits only recent code.** Frege moved to its current `core/` layout on 21 Oct 2026, and helpers such as `app.ok` and `data.ErrRecordNotFound` do not appear in earlier commits. Conventions change over time, so a spec describes one period of a codebase. Consequences:
- Golden checks, training data and the spec must come from the same convention period
- For Frege that period starts on 21 Oct 2026, so the temporal split date T must fall after it (training 21 Oct to T, golden after T)
- When a team changes its conventions, the golden set needs new checks from after the change

### Pilot 1: B1 on 53 seeded checks (6 Dec 2026, spec v0)

Plain Qwen2.5-Coder-7B Q4_K_M on Kronk (L4, 32,768-token context), 53 seeded checks over 18 rules, one run per mode.

| | `OPENAI_CONSTRAINED_OUTPUT=false` | `true` |
|---|---|---|
| Recall (file, rule, line ±3) | **0.000** | **0.000** |
| Rule hits (right rule named anywhere) | 0.019 | 0.075 |
| Failed checks | 20 of 53 (38%) | 5 of 53 (9%) |
| Findings | 59, all with a file | 117, **none** with a file or line |
| False positives per check | 1.11 | 2.21 |
| Checks with a false strict finding | 9% | 28% |
| Latency p50 / p95 | 14.0 s / 120 s (timeout) | 12.3 s / 64.6 s |

Why checks failed without constrained output: 5 findings with a line outside the file and 2 with a file not in the diff (production then errors the whole check), 4 empty `{}` replies, 3 timeouts and 1 broken JSON. In both modes, the same checks exceeded the model's context: 33,584 to 33,696 real tokens for checks estimated under the 30,000 budget, as predicted in section 3.

Reading:
- The scorer is not the cause. The few rule hits name the right rule but the wrong file, or no file at all
- Without constrained output the model often breaks production's validation, and the whole check is lost
- With constrained output nothing carries a location, because `file` and `line` are optional in the `CheckOutput` schema, and the model reports strict findings that are not there (MG-04 SQL injection 28 times)
- So the untrained local 7B is not usable for this task as is. That leaves room for C1, but the real bar is B0, which is not measured yet

Caveats: one run, seeded checks only, spec v0, and a one-line violation hidden in diffs of median about 10,000 tokens. Seeded checks can contain real violations, so the false positive numbers here are upper bounds.

Ideas from this pilot:
- Make `file` and `line` required in the output schema (line 0 still allowed when unknown). Constrained mode would then always give a location. OpenAI's strict mode needs every property required anyway, so this also removes the obstacle noted in decision 18
- C1 training data does not need a teacher model: seeded checks from the training period already have exact labels, and the target reply can be built in code, as in the Go JSON study

## 9. Threats to validity

- Seeded violations may be easier than real ones. Mitigation: report seeded and real results separately
- We write both the specs and the labels. Mitigation: two annotators, specs frozen before runs
- The hosted model can change without notice. Mitigation: record the date and model version, rerun B0 close to the final evaluation
- 300 checks is small. Mitigation: confidence intervals on everything, no claims inside the interval
- Training data built with the same rule styles can leak patterns into C1. Mitigation: temporal split, one held-out repository
- Seeded checks are mechanical one-line changes. A model, and especially a trained one, could learn to spot the mutation style instead of the rule. Mitigation: report real checks separately, vary mutations, and never train on mutations from the golden set
- Seeded checks start from real commits that may already contain violations. Findings on them that do not match the injected violation are not automatically false positives. Mitigation: false positives are measured on labeled real and clean checks; seeded checks measure recall

## 10. What already exists

- Backend runs against a local model through Kronk with configuration only (decision 18, branch `feature/local-model-structured-output`)
- QLoRA pipeline proven on a format task (study 06): adapters reach 100% format validity without loss of base skill, train in minutes on one L4
- Logging proxy and smoke test path

## 11. Plan

There is no budget for hosted API calls until next month (status 22 Nov 2026). Everything except B0 runs on our own GPU server at no extra cost, so B0 moves to the end.

| When | Step | Needs budget |
|---|---|---|
| Iteration 1 (to 18 Dec) | Write specs for `frege-backend` and `multiguard-backend` | No |
| | Evaluation harness and scoring script | No |
| | Golden set v0 (60 checks): seeded, real, clean | No |
| | Run B1 (local 7B, both output modes) on v0: first baseline numbers | No |
| Winter break | Finish the golden set (300) and the development split | No |
| | Build the C1 training pool with local teacher models (Qwen 14B, Gemma 26B) on Kronk | No |
| Next month, once budget exists | Run B0 on the golden set | Yes |
| Iteration 2 (18 Jan to 9 Apr) | Train C1, run all systems, statistical analysis, first QLoRA feasibility result | No |

Expected size of the B0 run: about 300 checks × 3 runs × roughly 2,000 to 3,000 input tokens = 2 to 3 million input tokens, plus a small amount of output. Check the provider's price on the run date. For a small hosted model this is likely a modest amount.

Local diff sources available now: `frege-backend` (1,684 commits, Apr to Nov 2026), `multiguard-backend` (152 commits). `frege-dashboard` has only 53 commits. gin and trpc can be cloned when needed.

## 12. Open decisions

1. Which hosted model and provider is B0
2. ~~Company approval to use Frege repositories~~ Approved for commits only. Still open: may Frege diffs be sent to the hosted B0 provider
3. Second annotator
4. Temporal split date T
5. Adoption margins in section 7
6. ~~Whether to add "Use the rule IDs from the specification" to the prompt~~ Not needed: the specs themselves ask for rule IDs
7. Team review of the rules, severities and modes in both specs, then freeze them
8. How to handle checks larger than the local model's context (section 3)
