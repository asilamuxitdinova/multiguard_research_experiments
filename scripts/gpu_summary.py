import csv, sys

rows = list(csv.reader(open(sys.argv[1])))[1:]
rows = [r for r in rows if int(r[1].split()[0]) > 0]

mem = [int(r[1].split()[0]) for r in rows]
util = [int(r[2].split()[0]) for r in rows]
power = [float(r[3].split()[0]) for r in rows]
temp = [int(r[4]) for r in rows]

busy = [u for u in util if u > 0]
print(f"job time logged:   {len(rows) * 5 // 60} min {len(rows) * 5 % 60} s")
print(f"peak memory:       {max(mem)} MiB")
print(f"avg utilization:   {sum(util) / len(util):.0f}%")
print(f"time GPU was busy: {100 * len(busy) / len(util):.0f}%")
print(f"avg power:         {sum(power) / len(power):.0f} W of 72 W")
print(f"max temperature:   {max(temp)} C")
