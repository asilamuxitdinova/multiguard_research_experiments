# 03. QLoRA experiment: Go functions as strict JSON

## Goal

Teach a small model (Qwen2.5-Coder-1.5B-Instruct) to answer Go coding problems in one fixed JSON format:

```json
{"code": "<the complete Go function>", "explanation": "<one sentence>"}
```

Two things are measured on every run:
- **Valid JSON:** the reply is exactly one JSON object with both fields, nothing else.
- **Tests pass:** the code passes the problem's Go tests (`go test`).

Project folder on the server: `~/go-json-tuner`.

## Data

| Set | Source | Problems | Used for |
|---|---|---|---|
| Train | MultiPL-E `mbpp-go` | 374 | Teacher generates answers, the student trains on them |
| Eval | MultiPL-E `humaneval-go` | 154 | Only for measuring. The student never sees these |

Script: [scripts/get_data.py](scripts/get_data.py).

## The evaluator: evalgo

A Go program using yzma ([scripts/evalgo/main.go](scripts/evalgo/main.go)). For each problem:

1. Fresh context (4096 tokens), so problems do not share memory
2. System prompt with the JSON format, user prompt "Complete this Go function:" plus the problem
3. Greedy generation, up to 768 tokens
4. Strict JSON check (no extra fields, no text before or after, both fields non-empty)
5. If JSON fails, dig the function out of the reply anyway, so coding skill is still measured
6. Build a test file (problem header + code + tests), fix imports with `goimports`, run `go test` with a 30 s timeout

Flags: `-model`, `-problems`, `-out`, `-n`, `-max-tokens`, `-sft` (save passing answers as training examples), `-grammar` (force the JSON format with a GBNF grammar).

**Bug we found in our own evaluator:** the first version passed broken JSON straight into the test file, which gave a false baseline of 9.7%. After the fix (find the function by name with brace matching, unescape `\n` when needed) the real baseline is 44.2%.

## Step 1. Baseline

Qwen2.5-Coder-1.5B-Instruct Q4_K_M, no training.

| Valid JSON | Tests pass | Time |
|---|---|---|
| 0/154 (0%) | 68/154 (44.2%) | 6m13s |

What the replies looked like:

| Reply type | Count |
|---|---|
| Wrapped in ` ```json ` | 97 |
| Wrapped in another ` ``` ` block | 57 |
| Cut off at the token limit | 4 (overlaps with the above) |

It always used markdown fences and often copied the whole file (`package`, `import`, test scaffolding).

## Step 2. Teacher: Gemma 4 26B-A4B

The teacher answered all 374 training problems. Only answers that passed `go test` were kept. For each kept answer, Go rebuilt a perfect JSON reply, so the training data has no format mistakes.

| Valid JSON | Tests pass | Examples saved | Time |
|---|---|---|---|
| 362/374 (96.8%) | 238/374 (63.6%) | 238 | 18m45s |

A 5-problem trial before that scored 5/5.

## Step 3. Training

Unsloth QLoRA ([scripts/train.py](scripts/train.py)).

| Setting | Value |
|---|---|
| Base | `unsloth/Qwen2.5-Coder-1.5B-Instruct`, loaded in 4-bit |
| LoRA | r=16, alpha=16, dropout 0, all attention and MLP projections |
| Data | 238 examples: 214 train, 24 validation |
| Batch | 4 per step, gradient accumulation 2 (effective 8) |
| Epochs | 3 (81 steps) |
| Learning rate | 2e-4, linear, 5 warmup steps, adamw_8bit |
| Loss on | The assistant reply only (`train_on_responses_only`) |
| Time | 81 s |

Loss at the end of training:

| Epoch | Train loss | Validation loss |
|---|---|---|
| 2.22 | | 0.2341 |
| 2.41 | 0.1917 | |
| 2.59 | 0.1802 | **0.2328** (lowest) |
| 2.78 | 0.1391 | |
| 2.96 | 0.1506 | 0.2336 |
| 3.00 | | 0.2340 |

Average train loss over the whole run: 0.2437.

Validation loss stopped improving around epoch 2.2 while train loss kept falling. No real overfitting (validation did not rise), but a third epoch added little. Use 2 to 3 epochs next time.

## Step 4. Export

[scripts/export.py](scripts/export.py): merge the adapter into the base weights, convert to GGUF, compress to Q4_K_M.

| Output | Size |
|---|---|
| `gguf/` merged model, 16-bit safetensors | 2.9 GB |
| `gguf_gguf/...Q4_K_M.gguf` | 941 MB |

Renamed to `~/models/qwen2.5-coder-1.5b-gojson-v1-q4_k_m.gguf`.

## Step 5. Evaluate the trained model

| | Valid JSON | Tests pass | Time |
|---|---|---|---|
| Base | 0/154 (0%) | 68/154 (44.2%) | 6m13s |
| Trained | **148/154 (96.1%)** | **74/154 (48.1%)** | **3m52s** |

Which problems changed ([scripts/compare.py](scripts/compare.py)):

| | Count |
|---|---|
| Fail to pass | 19 |
| Pass to fail | 13 |
| Net | +6 |

32 of 154 problems (21%) flipped. A sign test on 19 vs 13 gives p ≈ 0.38, so the +6 is not solid evidence of better coding.

Examples looked at:
- **Bad JSON (string_sequence):** correct code, but `fmt.Sprintf("%d", i)` was not escaped inside the JSON string, while `\" \"` in the same reply was.
- **Pass to fail (median):** a real logic bug. `make([]int, len(l))` followed by `append(copy, l...)` doubles the slice with zeros. The base model had used `sort.Ints(l)` and was correct.

## Step 6. Grammar comparison

A GBNF grammar in the sampler chain (grammar, then greedy) only allows tokens that keep the reply valid:

```
root   ::= "{" ws "\"code\"" ws ":" ws string ws "," ws "\"explanation\"" ws ":" ws string ws "}"
string ::= "\"" char+ "\""
char   ::= [^"\\\x00-\x1F] | "\\" (["\\/bfnrt] | "u" [0-9a-fA-F]{4})
ws     ::= [ \t\n]*
```

| Setup | Valid JSON | Tests pass | Time | Avg reply |
|---|---|---|---|---|
| Base | 0/154 (0%) | 68/154 (44.2%) | 6m13s | 1256 chars |
| Base + grammar | 151/154 (98.1%) | 69/154 (44.8%) | 42m24s | 1221 chars |
| Trained | 148/154 (96.1%) | 74/154 (48.1%) | 3m52s | 545 chars |
| Trained + grammar | 150/154 (97.4%) | 74/154 (48.1%) | 22m35s | 545 chars |

JSON failures of the trained model, with and without the grammar:

| Problem | No grammar | Grammar | Cause |
|---|---|---|---|
| string_sequence | fail | pass | Escaping |
| select_words | fail | pass | Escaping |
| strange_sort_list | fail | fail | Loop: repeats the same loop |
| is_multiply_prime | fail | fail | Loop: `a%(i+44)`, `a%(i+46)`, ... |
| sort_array | fail | fail | Loop: `isFirstInSubSubSubSub...Group` |
| file_name_check | fail | fail | Loop: `file_name[21]`, `[22]`, ... |

The grammar fixed every escaping mistake. The loops hit the 768-token limit before the closing `}`, and no grammar can fix that.

## Step 7. Serve with Kronk

Kronk 1.33.2. Adding our own GGUF works, although the manual does not document it:

```bash
mkdir -p ~/.kronk/models/asila/qwen2.5-coder-1.5b-gojson-v1
cp ~/models/qwen2.5-coder-1.5b-gojson-v1-q4_k_m.gguf ~/.kronk/models/asila/qwen2.5-coder-1.5b-gojson-v1/
kronk model index --local
kronk server start
```

Model ID: `asila/qwen2.5-coder-1.5b-gojson-v1-q4_k_m`. Endpoint: `http://localhost:11435/v1/chat/completions`, OpenAI format.

First request (reverse a string, temperature 0, training system prompt):

| | |
|---|---|
| Reply | One clean JSON object, no fences, `finish_reason: stop` |
| Tokens | 82 prompt, 100 completion |
| Speed | 182.6 tok/s |
| Time to first token | 82 ms |

The JSON was perfect, but the code does not compile: it swaps `s[i], s[j]` on a Go string, which is immutable. A good example of valid format with wrong code.

### Structured output (`response_format` with a JSON schema)

Kronk accepts the OpenAI `response_format: {type: json_schema}` field and enforces it with a grammar.

| Request | Reply | finish_reason | Speed |
|---|---|---|---|
| Training system prompt, no schema | Clean JSON, 100 tokens | stop | 182.6 tok/s |
| No system prompt, schema | Starts as JSON, then `\t\t\t...` until the limit | length (400) | 22.8 tok/s |
| Training system prompt, schema | Same reply as row 1, token for token | stop | 23.2 tok/s |

- The collapse in row 2 came from the missing system prompt, not from the schema. Without its training prompt the model is off distribution, and the grammar then pushes it into a loop of escaped tabs.
- With the training prompt the schema never had to step in, but it still cost 7.9x in speed for the same output.
- The cost is the same CPU grammar cost we measured in evalgo.

The `/v1/liveness` response includes the internal hostname with the GCP project ID. Crop it from screenshots.

## Step 8. Bigger student check: Qwen2.5-Coder-7B base

Same eval, untrained, `bartowski/Qwen2.5-Coder-7B-Instruct-GGUF` Q4_K_M (about 4.7 GB).

| Model | Valid JSON | Tests pass | Time |
|---|---|---|---|
| 1.5B base | 0/154 (0%) | 68/154 (44.2%) | 6m13s |
| 1.5B trained | 148/154 (96.1%) | 74/154 (48.1%) | 3m52s |
| **7B base** | **0/154 (0%)** | **114/154 (74.0%)** | 12m23s |

Model size moved the test score by 30 points. Training the 1.5B moved it by about 4, within noise. For skill, the base model matters far more than our data.

7B base on the 374 train problems, with `-sft ../data/train_7b.jsonl` (GPU not logged):

| Model on train set | Valid JSON | Tests pass | Examples saved | Time |
|---|---|---|---|---|
| Teacher Gemma 26B | 362/374 (96.8%) | 238/374 (63.6%) | 238 | 18m45s |
| 7B base | 0/374 (0%) | 238/374 (63.6%) | 238 | 27m18s |

Same count, different problems: 199 solved by both, 39 only by the teacher, 39 only by the 7B. Together they cover 277 of 374 problems. 97 are solved by neither.

The teacher is not stronger than the 7B at Go. `buildExample` recovered every explanation from the 7B's fenced replies.

## Step 9. Train the 7B on merged data

Data: `train.jsonl` (teacher, 238) plus `train_7b.jsonl` (7B self-distilled, 238) = 476 examples, 428 train and 48 validation. Tokens per example: max 712, avg 250.

Script `train7b.py`: same as `train.py` but `unsloth/Qwen2.5-Coder-7B-Instruct`, `data/train_merged.jsonl`, 2 epochs, `outputs_7b`, `lora_adapter_7b`. Trainable parameters 40.4M of 7.66B (0.53%).

| Epoch | Validation loss |
|---|---|
| 0.19 | 0.1547 |
| 0.56 | 0.1310 |
| 0.93 | 0.1215 |
| 1.30 | 0.1118 |
| 1.67 | 0.1044 |
| 2.00 | 0.1028 |

108 steps in 304.9 s (about 5 min). Average train loss 0.1477.

- Validation loss was still falling at the end, slowly. No sign of overfitting in 2 epochs.
- It is lower than the 1.5B's 0.233, but not directly comparable. Two solutions of the same problem can sit on both sides of the random split, which makes validation loss look better than it is.

## Step 10. Export and evaluate the trained 7B

Export with `export7b.py` (adapter `lora_adapter_7b`, output `gguf_7b`). The merged 16-bit model is about 15 GB, and Unsloth also caches the 15 GB base. Renamed to `~/models/qwen2.5-coder-7b-gojson-v1-q4_k_m.gguf`.

| Model | Valid JSON | Tests pass | Time |
|---|---|---|---|
| 1.5B base | 0/154 (0%) | 68/154 (44.2%) | 6m13s |
| 1.5B trained | 148/154 (96.1%) | 74/154 (48.1%) | 3m52s |
| 7B base | 0/154 (0%) | 114/154 (74.0%) | 12m23s |
| **7B trained** | **154/154 (100%)** | **116/154 (75.3%)** | **9m3s** |

7B base vs trained: 14 fail to pass, 12 pass to fail, 0 bad JSON. The +2 is noise. Skill was kept, the format is perfect without a grammar, and it is 27% faster because replies are shorter.

## Step 11. 14B baseline

`bartowski/Qwen2.5-Coder-14B-Instruct-GGUF` Q4_K_M (about 9 GB), untrained.

| Base model | Valid JSON | Tests pass | Time |
|---|---|---|---|
| 1.5B | 0% | 68/154 (44.2%) | 6m13s |
| 7B | 0% | 114/154 (74.0%) | 12m23s |
| 14B | 0% | 125/154 (81.2%) | 17m39s |

Returns shrink with size: +30 points from 1.5B to 7B, +7 from 7B to 14B. The 14B is 1.4x slower than the 7B.

7B base vs 14B base on eval: 22 fail to pass, 11 pass to fail (sign test p ≈ 0.08). Likely a real but modest gain.

14B base on the 374 train problems, with `-sft ../data/train_14b.jsonl`:

| Model on train set | Tests pass | Examples saved | Time |
|---|---|---|---|
| Teacher Gemma 26B | 238/374 (63.6%) | 238 | 18m45s |
| 7B base | 238/374 (63.6%) | 238 | 27m18s |
| 14B base | 264/374 (70.6%) | 264 | 44m16s |

`train_14b.jsonl` is kept for a future 14B round. The 14B was not trained in this study.

## Step 12. Runtime LoRA instead of merging

Merging a 14B needs about 100 GB of disk at peak. Instead, convert only the adapter to GGUF and apply it on top of the base GGUF at runtime.

```bash
python ~/.unsloth/llama.cpp/convert_lora_to_gguf.py lora_adapter_7b --base-model-id Qwen/Qwen2.5-Coder-7B-Instruct --outtype f16 --outfile lora_7b.gguf
```

The adapter file is 78 MB, vs 4.7 GB for the merged Q4_K_M model.

evalgo got a `-lora` flag: `llama.AdapterLoraInit` once after loading the model, `llama.SetAdaptersLora(ctx, adapters, []float32{1})` on every new context. `AdapterLoraInit` returns no error when loading fails, only an empty adapter, so the code also checks `adapter == 0`.

5-problem test with the base 7B plus adapter: 5/5 JSON, 5/5 tests (the base alone gives 0% JSON).

### Out of memory during the first full run

The first full run stopped at problem 118 with `Terminated`. The kernel log showed the OOM killer stopped `evalgo.test`, the test binary built from the model's code, at 31 GB of RAM. The model's code for one problem allocated without limit. Our 30 s timeout limits time, not memory.

Fix: run each `go test` in a cgroup with a memory cap.

```go
cmd := exec.CommandContext(tctx, "systemd-run", "--user", "--scope", "--quiet",
	"-p", "MemoryMax=2G", "-p", "MemorySwapMax=0", "go", "test", "-count=1", ".")
```

Checked first: a 500 MB allocation inside a 100 MB cap was killed. Earlier runs had no cap but did not hit this problem, so their numbers stand.

### Full run: runtime LoRA vs merged

| 7B trained, served as | Valid JSON | Tests pass | Time | File size |
|---|---|---|---|---|
| Merged, Q4_K_M | 154/154 (100%) | 116/154 (75.3%) | 9m3s | 4.7 GB |
| Base Q4_K_M + LoRA (f16) at runtime | 153/154 (99.4%) | 115/154 (74.7%) | 11m8s | 4.7 GB base + 78 MB adapter |

Merged vs runtime: 4 fail to pass, 5 pass to fail, 1 bad JSON. Only 9 of 154 problems flipped, the smallest churn of any comparison so far.

Same quality within noise. About 23% slower, from the extra adapter math per token (and a little from `systemd-run` per test). The method works, so the 14B round can skip merging.

## GPU usage per run

| Run | Logged time | Peak memory | Avg utilization | GPU busy | Avg power | Max temp |
|---|---|---|---|---|---|---|
| Teacher 26B (374 problems) | 16.5 min | 15424 MiB | 78% | 89% | 67 W | 81 C |
| Training | 2 min 25 s | 1796 MiB | 29% | 59% | 47 W | 78 C |
| Trained eval | 3 min 50 s | 1578 MiB | 57% | 74% | 61 W | 81 C |
| Base + grammar eval | 42 min 25 s | 1580 MiB | 10% | 99% | 41 W | 79 C |
| 7B training (476 examples, 2 epochs) | 6 min 30 s | 6614 MiB | 77% | 78% | 62 W | 80 C |
| 7B trained eval | 9 min 15 s | 4932 MiB | 86% | 93% | 67 W | 80 C |
| 14B base eval | 17 min 40 s | 9462 MiB | 94% | 98% | 70 W | 80 C |
| 7B base + LoRA at runtime eval | 11 min 25 s | 5040 MiB | 84% | 91% | 67 W | 81 C |
| 1.5B trained + grammar eval | 23 min 10 s | 1580 MiB | 10% | 95% | 40 W | 78 C |
| 1.5B export (merge, convert, quantize) | 4 min 30 s | 1504 MiB | 1% | 7% | 29 W | 57 C |
| 14B base on train set (self-distillation) | 44 min 45 s | 9458 MiB | 91% | 95% | 70 W | 81 C |

Notes:
- The baseline eval was not logged. The trained + grammar run was logged into `gpu_trained.csv`, which overwrote the log of the trained eval without grammar. The trained eval row above comes from the summary taken before that.
- Export runs almost entirely on the CPU. Both grammar runs kept the GPU at about 10% utilization.
- The training log includes Python start-up and model loading. Training itself was 81 s for the 1.5B and 305 s for the 7B.
- The 7B training peak may include Kronk's 1.6 GB if it was running.
- The 7B base runs on the eval and train sets were not logged.
- Idle gaps in eval runs come from `go test` running on the CPU between problems.
- During the grammar run the GPU mostly waited. The grammar check runs on the CPU over about 151k vocabulary tokens per step.
