# Scripts

Copies of what ran on the server in `~/go-json-tuner`. Run the Python ones there with the venv active.

| File | What it does |
|---|---|
| get_data.py | Downloads MultiPL-E Go problems into `data/` |
| evalgo/ | Runs a model on the problems, checks JSON, runs `go test` in a 2 GB memory cap. `-sft` saves training examples, `-grammar` forces the JSON format, `-lora` applies an adapter at runtime |
| train.py | QLoRA training of the 1.5B, saves `lora_adapter/` |
| train7b.py | QLoRA training of the 7B on the merged data, saves `lora_adapter_7b/` |
| export.py, export7b.py | Merge an adapter and write a Q4_K_M GGUF |
| analyze.py | Counts reply types in a results file |
| compare.py | Shows which problems changed between two result files |
| gpu_summary.py | Summarizes an `nvidia-smi` CSV log |

Update these copies from the server with `./sync-scripts.sh` in the repo root.
