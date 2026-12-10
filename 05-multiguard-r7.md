# 05. Link to Multiguard R7

## Background

Multiguard is a CI deployment gate. Its rule is: deterministic tools first, classical ML second, LLM last. The only per-check LLM call is the **convention review** in the backend (`internal/genkit`). It sends the diff to an OpenAI-compatible provider through `OPENAI_BASE_URL` and `OPENAI_MODEL_NAME`, and gets back findings in this schema:

```
{kind, rule_id, severity, mode, message, file, line}
```

Track R7 (Iteration 2, 18 Jan to 9 Apr 2027) asks whether a QLoRA-tuned small model can replace that call.

## What the Go JSON experiment already shows

| Question for R7 | What we learned |
|---|---|
| Can a 1.5B model learn a fixed JSON schema? | Yes. 0% to 96% with 238 examples and 81 s of training |
| Is fine-tuning needed for the format? | No. A grammar alone gives 98%. Format is not the right success measure |
| What does fine-tuning add? | Speed (11x vs base + grammar) and shorter replies |
| Can it serve on our hardware? | Yes. 1.6 GB of GPU memory, about 1.5 s per reply |
| Is there a cheap fallback signal? | Yes. A reply that hits the token limit means the model is unsure |

## What this means for the R7 design

- **Judge on findings, not JSON.** Measure precision and recall of the reported violations against known answers.
- **Baseline to beat:** base model + grammar, plus the current hosted LLM.
- **Where fine-tuning should help:** knowing the team's own conventions. A grammar cannot teach that.
- **Serving:** Kronk is OpenAI-compatible, so the backend only needs a new `OPENAI_BASE_URL`.
- **Structured output:** Kronk accepts and enforces `response_format` with a JSON schema. The backend calls `genkit.GenerateData[CheckOutput]` (`internal/genkit/flow.go`), but `genkit.go` declares the model with `Output: ["text"]` and no constrained output. So GenKit most likely puts the schema into the prompt and parses JSON from plain text, with no `response_format` and no grammar cost. Still to confirm by logging the real request.
- **The task differs from the Go JSON study.** Input is one user message (spec plus unified diffs), output is `{"findings": [{kind, rule_id, severity, mode, message, file, line}]}`. The Go JSON adapters do not transfer. R7 needs its own adapter.
- **Cost of the schema:** on Kronk it made the tuned model 7.9x slower (182.6 to 23.2 tok/s) for the same reply. Options for R7: a tuned model without the schema plus validation in Go with a fallback, or keep the schema and accept the cost. Measure both.
- **Use the training prompt in production.** Without it the tuned model fell into a loop under the schema.

## First integration test: backend smoke test against Kronk (22 Nov 2026)

Setup: plain Qwen2.5-Coder-7B Q4_K_M on Kronk, SSH tunnel from the laptop, `go test ./internal/genkit -run TestFlowSmoke` with `OPENAI_BASE_URL` pointed at Kronk. A logging proxy ([scripts/logproxy.py](scripts/logproxy.py)) captured the traffic.

What GenKit sends:
- One user message with two text parts: the review prompt, then "Output should be in JSON format and conform to the following schema" with the `CheckOutput` JSON schema
- `response_format: {"type": "json_object"}`, plain JSON mode, not `json_schema`

What came back: `{}`, 1 token, `finish_reason: stop`, in about 4 s. GenKit rejected it: `findings is required`.

So the path works end to end (GenKit to Kronk to the GPU and back), and the untrained 7B fails the output format. With JSON mode the grammar only forces "some JSON object", and the shortest one is `{}`.

Same saved request, sent three ways (plain 7B on Kronk):

| Variant | `response_format` | Reply | Tokens | Speed |
|---|---|---|---|---|
| A, what GenKit sends | `json_object` | `{}` | 1 | |
| B | none | Correct shape, but in a ```` ```json ```` fence, and a false positive that repeats the spec | 79 | 51.2 tok/s |
| C | strict `json_schema` with `CheckOutput` | `{"findings":[]}`, correct shape and correct answer | 5 | 17.7 tok/s |

The grammar is slower per token, but findings replies are short, so the absolute cost per check is small. Prompt processing dominates.

Why GenKit sends `json_object`: in GenKit v1.11.0 (`ai/generate.go`), the schema is kept in the request only if the model declares constrained output support. Multiguard's `genkit.go` does not, so GenKit drops the schema, writes it into the prompt instead, and `compat_oai` falls back to `json_object`. Declaring `Constrained: ai.ConstrainedSupportAll` in `ModelSupports` should make `compat_oai` send strict `json_schema` (variant C). Check that the hosted provider supports strict `json_schema` before changing production.

### Backend fixes (local branch `feature/local-model-structured-output`, commit 2f621ab, not pushed)

Found while fixing: `compat_oai.DefineModel` in GenKit v1.11.0 does not register the model, so the `ModelSupports` in `genkit.go` were never used. GenKit resolved the model dynamically with default supports.

Changes:
- `genkit.New` registers the model with `genkit.DefineModel`, wrapping the `compat_oai` model
- New `OPENAI_CONSTRAINED_OUTPUT` (default `false`). `true` makes GenKit send strict `json_schema` and stop pasting the schema into the prompt
- Prompt without stray tabs
- Smoke test uses `OPENAI_MODEL_NAME`, `OPENAI_CONSTRAINED_OUTPUT`, a real unified diff, and skips when the model name is missing
- `.env.example`, README and `DECISIONS.md` entry 18

Smoke test after the fixes, plain 7B on Kronk:

| Mode | Request | Reply | Test |
|---|---|---|---|
| `OPENAI_CONSTRAINED_OUTPUT=false` | `json_object`, schema in prompt (474 prompt tokens) | `{"findings":[]}`, correct | PASS |
| `OPENAI_CONSTRAINED_OUTPUT=true` | strict `json_schema` (363 prompt tokens) | one finding that repeats the spec, false positive | PASS |

Before the fixes the same model returned `{}`. One sample only. Format is now fixed in both modes; judgment is the R7 question.

Side notes for the backend audit:
- The smoke test reads `OPENAI_MODEL`, `config.go` reads `OPENAI_MODEL_NAME`
- `buildPrompt` uses an indented raw string, so the prompt sent to the model contains stray tabs
- The smoke test sends a whole file, not a unified diff, so it does not match what the prompt describes

## Idea for later: intent vs implementation check

Ask whether a function's code does what its comment says. A mismatch often means a bug, sometimes a risk.

The Go JSON study already produced labeled data for this. Every model answer on the 374 train and 154 eval problems was checked with `go test`:
- comment plus code that passed: "matches"
- comment plus code that failed: "does not match"

That is roughly 2,000 examples labeled by tests, not by a model. A small classifier or a small adapter could answer `{"matches": bool, "reason": "..."}`.

Not chosen instead: having the Go JSON adapter explain code and a second model judge the explanation. The adapter writes new code and does not explain existing code, a one-sentence summary drops the details that matter for security, explanations can be wrong or misleading, and it costs two LLM calls per check.

## Planned dataset

1. Take real diffs from the repo history
2. Inject known convention violations, so every example has a correct answer
3. Write the expected findings in the backend's Finding schema
4. Classical pre-filter first, so the model only sees diffs that need it
5. Same pipeline as the Go experiment: teacher, verify, train, export GGUF, evaluate, serve with Kronk
