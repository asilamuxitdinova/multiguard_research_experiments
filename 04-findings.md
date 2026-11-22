# 04. Findings so far

## Conclusions

1. **Fine-tuning taught the format, not the skill.** 238 examples and 81 seconds of training took valid JSON from 0% to 96.1%. Test pass rate went from 44.2% to 48.1%, but 19 problems got fixed and 13 broke, so that change is within noise (sign test p ≈ 0.38).

2. **A grammar alone also gives the format.** The untrained model with a GBNF grammar reached 98.1% valid JSON with no loss in tests (44.8%). My guess that forcing the format would hurt the code was wrong.

3. **Fine-tuning's real win is speed.** The trained model gives the same format 11x faster than base + grammar (3m52s vs 42m24s). Its replies are 2.3x shorter (545 vs 1256 chars), because it dropped the fences, `package`, `import` and test scaffolding.

4. **Grammars are expensive here, and the cost is CPU time.** Adding the grammar made the trained model about 6x slower. GPU utilization fell to 10% while the CPU checked each token against the rules.

5. **The grammar fixes escaping, not thinking.** It fixed both escaping mistakes. The 4 remaining failures are repetition loops on problems the model cannot solve. Hitting the token limit is a free "model is unsure" signal.

6. **On this GPU, data is the bottleneck, not training.** Training took 81 s and used 1.8 GB of 24 GB. The teacher run took 18m45s and used 15 GB. To keep the GPU busy, put effort into generating more and better data.

7. **The small model leaves the L4 mostly free.** 1.6 GB of memory during eval. One L4 could serve this model to many users at once.

8. **Validation loss flattened at epoch 2.** About 0.233 from epoch 2.2 on. Use 2 to 3 epochs.

9. **Model size decides skill.** Qwen2.5-Coder-7B base scored 74.0% vs 44.2% for the 1.5B. That 30-point gap is far bigger than anything training gave.

10. **The method scales to 7B and works better there.** Trained on 476 examples (teacher plus self-distilled), the 7B reached 100% valid JSON with no grammar, kept its skill (75.3%, noise vs 74.0%), and got 27% faster. Training took 5 minutes.

11. **The teacher was not better than the student.** Gemma 26B and Qwen-Coder 7B both solved 238 of 374 train problems, but different ones (199 shared, 39 each alone). Combining them covered 277 problems.

12. **Bigger models use the GPU better.** 7B training averaged 77% utilization vs 29% for the 1.5B, at 6.6 GB of 24 GB. 14B is the largest model that should still train on one L4.

13. **Model-generated code is untrusted.** One generated solution used 31 GB of RAM and took down the whole eval. Limit time, memory and anything else risky (network, files) when running code a model wrote. We now run every test in a cgroup capped at 2 GB.

14. **A LoRA adapter is tiny.** 78 MB for the 7B, vs 4.7 GB merged. Applying it at runtime avoids the merge step and its disk cost, and one base model can carry different adapters.

## Caveats

- One run per setup, greedy decoding. No repeated runs or seeds.
- 154 eval problems is a small set. Differences under about 10 problems are not reliable.
- MultiPL-E tests are translated from Python. Some may be strict about details (for example float formatting).
- The teacher only kept answers it got right, so the data leans toward easier problems.
- Our evaluator had a bug at first (false 9.7% baseline). The numbers here are from the fixed version.

## Open questions

- Would a bigger student (Qwen2.5-Coder-7B) or more data (teacher retries with sampling) improve the tests, not just the format?
- Does a top-k step before the grammar (check 40 tokens instead of 151k) remove most of the slowdown?
- Does Kronk support the structured output request that Multiguard's GenKit client sends?
- Why did SmolLM2 print `?????`?
- Why does Gemma E4B use less GPU memory than expected?

## Ideas to use the GPU better

- Overlap `go test` with generation of the next problem, so the GPU does not wait.
- Let the teacher retry failed problems with sampling to get more training examples.
- Bigger batch and longer sequences in training. There is plenty of memory left.

## Article angles

- Running models from Go with no CGo (yzma), and serving them with Kronk.
- The bandwidth rule: why 7B runs at half the speed of 3B.
- "Fine-tuning vs grammar": the four-row table, with speed and quality.
- Honest evaluation: our own evaluator bug, and churn hiding behind a net number.
- Make the setup reproducible. Crop the IP and project ID from screenshots.
