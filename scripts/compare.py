import json, sys

def load(path):
    return {r["name"]: r for r in map(json.loads, open(path))}

a, b = load(sys.argv[1]), load(sys.argv[2])
fixed = [n for n in a if not a[n]["pass"] and b[n]["pass"]]
broken = [n for n in a if a[n]["pass"] and not b[n]["pass"]]
bad_json = [n for n in b if not b[n]["json_ok"]]

print(f"fail -> pass: {len(fixed)}")
for n in fixed: print("  ", n)
print(f"pass -> fail: {len(broken)}")
for n in broken: print("  ", n)
print(f"bad JSON in {sys.argv[2]}: {len(bad_json)}")
for n in bad_json: print("  ", n)
