# 06. JSON study: final summary

Closed on 22 Nov 2026. This page stands on its own for the team and the article. Every number comes from [03-qlora-go-json.md](03-qlora-go-json.md).

## Question

Can QLoRA teach a small local model to answer in one strict JSON format, without hurting what it can do, and is it worth it compared with simply forcing the format with a grammar?

Task: complete a Go function and reply only with `{"code": "...", "explanation": "..."}`.
Measured on 154 HumanEval Go problems (MultiPL-E) that no model was trained on. Valid JSON is checked strictly. Code is checked with `go test`.

## What this study proves

This study proves the QLoRA pipeline works on our hardware and that adapters reliably teach output format and behavior without hurting the base model. It is the blueprint for training future models. Whether adapters can also teach domain knowledge, such as project conventions, is the open question R7 will test.

| Proven | Not proven |
|---|---|
| The pipeline works end to end on one L4, driven from Go | That an adapter raises skill or adds new knowledge |
| An adapter teaches a fixed format: 0% to 100% valid JSON on the 7B, no grammar | |
| No loss of base model skill: 74.0% to 75.3%, within noise | |
| Cheap: minutes of training, a 78 MB adapter, about 1 GPU hour per 7B round | |
| A sound process: verified data, held-out eval, churn checks, baselines | |

## The blueprint for future training

1. Pick the base model by measuring it untrained on a held-out set. Size decides skill.
2. Generate training answers with a teacher and with the base model itself. Keep only answers that a program verifies.
3. Rebuild every kept answer into the exact target format in code, so training data has no format mistakes.
4. Train QLoRA for 2 to 3 epochs and watch validation loss.
5. Evaluate on the held-out set against the untrained base, and check churn, not only totals.
6. Serve as base plus runtime adapter while experimenting. Merge only for final serving speed.
7. Use the exact training prompt in production, and sandbox anything the model produces.

## Setup

- One NVIDIA L4 (24 GB) on Google Cloud
- Inference from Go with yzma (llama.cpp, no CGo), serving with Kronk
- Training with Unsloth QLoRA (4-bit base, LoRA r=16)
- Training data: only answers that passed `go test`, rebuilt by Go into perfect JSON

## Results

| Model | Setup | Valid JSON | Tests pass | Time (154 problems) |
|---|---|---|---|---|
| 1.5B | Base | 0% | 44.2% | 6m13s |
| 1.5B | Base + grammar | 98.1% | 44.8% | 42m24s |
| 1.5B | Trained, 238 examples | 96.1% | 48.1% | 3m52s |
| 1.5B | Trained + grammar | 97.4% | 48.1% | 22m35s |
| 7B | Base | 0% | 74.0% | 12m23s |
| 7B | Trained, 476 examples, merged | **100%** | 75.3% | 9m3s |
| 7B | Trained, base + 78 MB adapter at runtime | 99.4% | 74.7% | 11m8s |
| 14B | Base | 0% | 81.2% | 17m39s |

Training cost: 81 s for the 1.5B, 5 min for the 7B. A full 7B round (generate data, train, export, eval) took about 1 hour of GPU time.

Serving the trained 1.5B with Kronk: 182.6 tok/s, 82 ms to first token. With `response_format` (JSON schema) it dropped to 23.2 tok/s for the same reply.

## Conclusions

1. **QLoRA teaches format, not skill.** JSON went from 0% to 96–100%. Test scores moved by +1 to +4 points, which is within noise for 154 problems (many problems flipped both ways).
2. **Skill comes from the base model.** 1.5B to 7B gave +30 points, 7B to 14B gave +7. Choose a base model strong enough for the task first.
3. **A grammar also gives the format, but it is slow.** 6–8x slower in our evaluator and in Kronk, because the grammar check runs on the CPU while the GPU waits. It does not hurt quality.
4. **Training removes the need for the grammar.** The trained 7B reached 100% valid JSON with no grammar, and replies got shorter, so it was also 27% faster than its base.
5. **What a grammar cannot fix.** It fixes escaping mistakes. It cannot fix repetition loops on problems the model cannot solve. Hitting the token limit is a free "model is unsure" signal.
6. **The teacher does not have to be bigger.** Gemma 26B and Qwen-Coder 7B solved the same number of train problems, but different ones. Combining their answers gave more coverage. The 7B learned well from its own correct answers (self-distillation).
7. **Runtime adapters are a cheap alternative to merging.** 78 MB instead of a 4.7 GB model and about 30 GB of temporary disk. Same quality (only 9 of 154 problems flipped), about 23% slower.
8. **On this GPU, data generation is the main work.** Training is minutes. Generating and checking data is most of the GPU time. Bigger models use the L4 fully (14B eval: 98% busy, 70 W of 72 W).
9. **Treat model-written code as untrusted.** One generated solution used 31 GB of RAM and took down the run. Every test now runs in a cgroup capped at 2 GB.
10. **Small operational traps.** Kronk falls back to the CPU without an error when CUDA 13 libraries are missing. `AdapterLoraInit` in yzma returns no error on a failed load. Always check `kronk devices` and validate inputs.

## Caveats

- One greedy run per setup, no repeats or seeds
- 154 eval problems, so differences under about 10 problems are not reliable
- MultiPL-E tests are translated from Python and can be strict
- Training data is biased toward problems the models could already solve

## Not done (future work)

- Train the 14B. Its self-distilled data is ready: it solved 264/374 train problems (70.6%), more than the teacher and the 7B (238 each)
- Automated round pipeline that runs generate, train, export and eval overnight
- More data: teacher retries with sampling, Exercism Go exercises
- Top-k before the grammar to cut its cost
- Serve adapters through Kronk's `lora/` folder

## For Multiguard R7

- Judge a tuned reviewer on the quality of its findings, not on valid JSON. A grammar alone already gives valid JSON.
- Baseline to beat: base model plus schema.
- Use the exact training prompt in production.
- Kronk accepts GenKit-style `response_format`, but it costs about 8x in speed.
- Run anything the model produces in a sandbox.
