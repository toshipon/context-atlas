#!/usr/bin/env python3
"""Times `atlas index` as a full rebuild and as an update, from process start to exit.

    CGO_ENABLED=0 go build -trimpath -o /tmp/atlas ./cmd/atlas
    python3 docs/measurements/update-cost.py /tmp/atlas <project> <file-to-change> [runs]

The project must have been indexed once and its files must be older than a few seconds, or
every file is read (sourcefs.TagOf). Each round runs, in this order: a full rebuild, an update
with nothing changed, an update after one file was changed, and `atlas status`, which only
loads the index. It prints the mean and the standard deviation of each in milliseconds, the
peak resident memory, what the last run of each said about its documents, and the sizes of the
two files.
"""
import json, os, statistics, subprocess, sys, time

atlas, project, changed = sys.argv[1], sys.argv[2], sys.argv[3]
runs = int(sys.argv[4]) if len(sys.argv) > 4 else 20
target = os.path.join(project, changed)
original = open(target, encoding="utf-8").read()


def run(*args):
    started = time.perf_counter()
    done = subprocess.run(["/usr/bin/time", "-l", atlas, *args, "--dir", project, "--json"], capture_output=True, text=True)
    elapsed = (time.perf_counter() - started) * 1000
    if done.returncode != 0:
        sys.exit(f"atlas {args} failed: {done.stdout} {done.stderr}")
    memory = next((int(line.split()[0]) for line in done.stderr.splitlines() if "maximum resident set size" in line), 0)
    return elapsed, memory / (1024 * 1024), json.loads(done.stdout)


def change(round_number):
    # Another text every round, written with a time of its own that is long enough ago.
    with open(target, "w", encoding="utf-8") as file:
        file.write(original + f"\nMeasured round {round_number}.\n")
    when = time.time() - 3600 + round_number
    os.utime(target, (when, when))


cases = {"full rebuild": ("index", "--full"), "update, nothing changed": ("index",), "update, one file changed": ("index",), "status": ("status",)}
times = {name: [] for name in cases}
memory = {name: 0.0 for name in cases}
said = {}
run("index", "--full")
for round_number in range(runs):
    for name, args in cases.items():
        if name == "update, one file changed":
            change(round_number)
        elapsed, peak, output = run(*args)
        times[name].append(elapsed)
        memory[name] = max(memory[name], peak)
        said[name] = output.get("update", {})
with open(target, "w", encoding="utf-8") as file:
    file.write(original)

full = statistics.mean(times["full rebuild"])
for name in cases:
    mean, deviation = statistics.mean(times[name]), statistics.stdev(times[name])
    documents = said[name].get("documents", {})
    print(f"{name:26} {mean:8.1f} ± {deviation:6.1f} ms  {memory[name]:6.1f} MiB  x{full / mean:5.2f}  {said[name].get('mode', '')} {documents}")
for name in ("atlas-index.json", "atlas-state.jsonl"):
    print(f"{name}: {os.path.getsize(os.path.join(project, '.atlas', name))} bytes")
print(f"{runs} runs each; load average {os.getloadavg()[0]:.1f}")
