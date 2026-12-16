"""Summarizes the frames MYGO_FRAME_STATS logged, read from stdin."""
import re, sys

LINE = re.compile(r"(\d\d):(\d\d):(\d\d\.\d+).*frame \d+ took ([\d.]+) ms: animation ([\d.]+), layout ([\d.]+).*?paint ([\d.]+).*?present ([\d.]+) \((.*)")
at, total, layout, paint, present, part = [], [], [], [], [], 0
for line in sys.stdin:
    m = LINE.search(line)
    if not m:
        continue
    h, mi, s, t, _, la, pa, pr, rest = m.groups()
    at.append(int(h) * 3600 + int(mi) * 60 + float(s))
    total.append(float(t)); layout.append(float(la)); paint.append(float(pa)); present.append(float(pr))
    part += "redrew" in rest
if not total:
    sys.exit(f"{sys.argv[1]:<20} no frames")

def q(v, f):
    v = sorted(v)
    return v[min(len(v) - 1, int(len(v) * f))]

gaps = [b - a for a, b in zip(at, at[1:]) if b - a < .2]  # longer ones are idle
fps = len(gaps) / sum(gaps) if gaps else 0
slow = sum(t > 17.5 for t in total) * 100 // len(total)
print(f"{sys.argv[1]:<20} frames {len(total):4}  fps {fps:5.1f}  total p50 {q(total,.5):6.1f} p90 {q(total,.9):6.1f} max {max(total):6.1f}  over 17 ms {slow:3}%"
      f"  | layout p90 {q(layout,.9):5.1f} max {max(layout):6.1f}  paint p90 {q(paint,.9):5.1f} max {max(paint):6.1f}  present p50 {q(present,.5):5.1f}  in part {part}")
