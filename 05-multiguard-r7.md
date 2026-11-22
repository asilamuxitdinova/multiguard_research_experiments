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
- **Structured output:** Kronk accepts and enforces `response_format` with a JSON schema. The backend calls `genkit.GenerateData[CheckOutput]` (`internal/genkit/flow.go`), which probably sends such a schema. Still to confirm by logging the real request.
- **Cost of the schema:** on Kronk it made the tuned model 7.9x slower (182.6 to 23.2 tok/s) for the same reply. Options for R7: a tuned model without the schema plus validation in Go with a fallback, or keep the schema and accept the cost. Measure both.
- **Use the training prompt in production.** Without it the tuned model fell into a loop under the schema.

## Planned dataset

1. Take real diffs from the repo history
2. Inject known convention violations, so every example has a correct answer
3. Write the expected findings in the backend's Finding schema
4. Classical pre-filter first, so the model only sees diffs that need it
5. Same pipeline as the Go experiment: teacher, verify, train, export GGUF, evaluate, serve with Kronk
