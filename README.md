# Experiment notes: yzma, Kronk and QLoRA on one L4

Running notes for the team assignment (learn yzma and Kronk, write a public article comparing models, keep the GPU busy with QLoRA training) and for Multiguard track R7.

Last updated: 22 Nov 2026. The JSON study is closed. Start with [06-json-study-summary.md](06-json-study-summary.md).

## Files

| File | What is in it |
|---|---|
| [01-server-setup.md](01-server-setup.md) | The GCP L4 server, drivers, CUDA, yzma, problems we hit and how we fixed them |
| [02-inference-speed.md](02-inference-speed.md) | First runs with `ask-demo`: speed and memory for Qwen and Gemma, laptop vs L4 |
| [03-qlora-go-json.md](03-qlora-go-json.md) | The QLoRA experiment step by step, with every number |
| [04-findings.md](04-findings.md) | Conclusions so far, caveats, open questions, article angles |
| [05-multiguard-r7.md](05-multiguard-r7.md) | How this work feeds Multiguard R7 |
| [06-json-study-summary.md](06-json-study-summary.md) | Final summary of the JSON study: question, results, conclusions, future work |
| [07-r7-evaluation-protocol.md](07-r7-evaluation-protocol.md) | Draft R7 evaluation protocol: golden set, matching, metrics, statistics, open decisions |
| [DECISION.md](DECISION.md) | Multiguard decisions log: what we did, where it is, what we decided, open decisions |
| [scripts/](scripts/) | Copies of the scripts we ran on the server |

## Where we are

| Step | Status |
|---|---|
| Server setup (driver, CUDA 12, yzma) | Done |
| Inference speed runs (Qwen 3B/7B, Gemma E4B) | Done. Gemma 12B, 26B and SmolLM2 still to run |
| QLoRA: data, teacher, training, export, eval | Done |
| QLoRA: grammar comparison | Done |
| Serve the tuned model with Kronk | Done. 182 tok/s, 82 ms to first token |
| Kronk structured output (`response_format`) test | Done. Supported, but 7.9x slower |
| 7B round: baseline, self-distillation, training, eval | Done. 100% JSON, 75.3% tests |
| 14B baseline | Done. 81.2% tests |
| Runtime LoRA instead of merging | Done. Same quality, 78 MB adapter |
| JSON study | Closed. 14B training left as future work |
| Automated round pipeline | Future work |
| Multiguard R7 dataset | Next |
| Article and team presentation | After that |

## Headline result

Qwen2.5-Coder-1.5B, 154 HumanEval Go problems it never saw:

| Setup | Valid JSON | Tests pass | Time |
|---|---|---|---|
| Base | 0.0% | 44.2% | 6m13s |
| Base + grammar | 98.1% | 44.8% | 42m24s |
| Trained (QLoRA) | 96.1% | 48.1% | 3m52s |
| Trained + grammar | 97.4% | 48.1% | 22m35s |

Qwen2.5-Coder-7B, same problems:

| Setup | Valid JSON | Tests pass | Time |
|---|---|---|---|
| Base | 0.0% | 74.0% | 12m23s |
| Trained (QLoRA, 476 examples) | **100%** | 75.3% | 9m3s |

Fine-tuning taught the format and made replies shorter and faster. It did not clearly improve coding skill. Skill comes from the base model size. A grammar alone also gives the format, but it is slow because it runs on the CPU. The trained 7B reached 100% valid JSON with no grammar.
