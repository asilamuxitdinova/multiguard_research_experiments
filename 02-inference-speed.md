# 02. Inference speed with ask-demo

`ask-demo` is a small yzma program: load a GGUF model, apply its chat template, generate up to 200 tokens with greedy sampling, print tokens per second.

```bash
go run . ~/models/<model>.gguf "your question"
```

## Results

| Model | Machine | Speed | GPU memory |
|---|---|---|---|
| Qwen2.5-3B-Instruct Q4_K_M | Laptop CPU | 11 tok/s | |
| Qwen2.5-3B-Instruct Q4_K_M | L4 | 100 tok/s | 2380 MiB |
| Qwen2.5-7B-Instruct Q4_K_M | L4 | 50 tok/s | 4726 MiB |
| Gemma 4 E4B (QAT q4_0) | L4 | 59 tok/s | 3524 MiB peak |

GPU memory for the 3B model started at 194 MiB and grew to 2380 MiB as the model loaded.

Not run yet: Gemma 4 12B, Gemma 4 26B-A4B, SmolLM2-1.7B-Instruct. Run them with logs on:

```bash
go run . MODEL "question" 2>&1 | tee <name>.log
grep -E "buffer size|offload|tokens/s" *.log
```

## What we learned

- **The bandwidth rule.** Generation speed is about memory bandwidth divided by the bytes read per token. The 7B model is about 2x the bytes of the 3B, and it runs at half the speed (100 vs 50 tok/s).
- **MoE models are faster than their size suggests.** Gemma 4 26B-A4B has 26B weights but only about 4B are active per token, so it reads far less per token than a dense 26B.
- **Gemma E4B uses less GPU memory than expected.** Probably because its per-layer embeddings stay in RAM. Not confirmed yet.
- **CPU and GPU can give different greedy answers.** Small float differences change which token is "most likely" at close calls, and after that the whole reply differs.
- **Base vs instruct.** Base models continue text, instruct models answer questions. Use instruct models for chat.
- **Chat templates matter.** The model only answers well if the prompt is wrapped in its own format. yzma `pkg/template` runs the real Jinja template from the GGUF file.
- **SmolLM2 printed `?????`.** Not investigated yet.
- **Old training data.** A model cannot know events after its training cutoff. It answers from memory, not from the internet.
