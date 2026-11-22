import json
from datasets import load_dataset

for config, out in [("mbpp-go", "data/train_problems.jsonl"), ("humaneval-go", "data/eval_problems.jsonl")]:
	rows = load_dataset("nuprl/MultiPL-E", config, split="test")
	with open(out, "w") as f:
		for r in rows:
			f.write(json.dumps({"name": r["name"], "prompt": r["prompt"], "tests": r["tests"]}) + "\n")
	print(config, "->", out, len(rows), "problems")
