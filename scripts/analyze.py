import json, sys
from collections import Counter

counts = Counter()
for line in open(sys.argv[1]):
    out = json.loads(line)["output"].strip()
    if out.startswith("```json"):
        counts["wrapped in ```json"] += 1
    elif out.startswith("```"):
        counts["wrapped in another ``` block"] += 1
    elif out.startswith("{"):
        counts["starts with { but invalid"] += 1
    else:
        counts["starts with text"] += 1
    if not out.endswith(("}", "```")):
        counts["cut off, hit the token limit"] += 1

for kind, n in counts.most_common():
    print(f"{n:4}  {kind}")
