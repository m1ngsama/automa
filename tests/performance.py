"""Check startup and catalog costs on macOS and Linux."""

import os
import re
import resource
import statistics
import subprocess
import sys
import time
from pathlib import Path


def check(name, value, limit, unit):
    print(f"{name}: {value:.2f} {unit} (limit {limit})", flush=True)
    if value > limit:
        raise SystemExit(f"{name} exceeded {limit} {unit}")


def startup():
    expected = "automa v" + Path("VERSION").read_text().strip()
    timings = []
    for _ in range(11):
        start = time.perf_counter_ns()
        output = subprocess.check_output(["./automa", "--version"], text=True)
        timings.append((time.perf_counter_ns() - start) / 1e6)
        if output.strip() != expected:
            raise SystemExit(f"Expected {expected}, got {output!r}")
    rss = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss
    check("Median startup", statistics.median(timings), 100, "ms")
    check("Peak startup RSS", rss / (1048576 if sys.platform == "darwin" else 1024), 48, "MiB")
    check("Stripped executable", Path("automa").stat().st_size / 1048576, 16, "MiB")


def catalog():
    output = subprocess.check_output(
        ["go", "test", "./internal/catalog", "-run=^$", "-bench=^BenchmarkCatalog$",
         "-benchmem", "-benchtime=200ms"], text=True
    )
    print(output)
    budgets = {"Prefix": (5, 32), "Description": (5, 16), "Missing": (5, 16), "Unchanged": (5000, 32768)}
    for name, (ms, kib) in budgets.items():
        match = re.search(rf"BenchmarkCatalog/{name}(?:-\d+)?\s+\d+\s+([\d.]+) ns/op\s+(\d+) B/op", output)
        if not match:
            raise SystemExit(f"No result for {name}")
        check(name, float(match[1]) / 1e6, ms, "ms/op")
        check(name, int(match[2]) / 1024, kib, "KiB/op")


os.chdir(Path(__file__).resolve().parents[1])
startup()
catalog()
