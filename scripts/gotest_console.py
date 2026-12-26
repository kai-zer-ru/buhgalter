#!/usr/bin/env python3
"""Print `go test -json` events as they arrive."""

from __future__ import annotations

import json
import sys


def main() -> int:
    failed = False
    for raw in sys.stdin:
        line = raw.strip()
        if not line:
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            sys.stdout.write(raw)
            sys.stdout.flush()
            continue
        action = event.get("Action")
        if action == "output":
            sys.stdout.write(event.get("Output", ""))
            sys.stdout.flush()
            continue
        if action not in {"pass", "fail", "skip"} or event.get("Test"):
            continue
        pkg = event.get("Package", "")
        elapsed = event.get("Elapsed")
        suffix = f"\t{elapsed:.3f}s" if isinstance(elapsed, (int, float)) else ""
        if action == "pass":
            sys.stdout.write(f"ok  \t{pkg}{suffix}\n")
        elif action == "skip":
            sys.stdout.write(f"?   \t{pkg}{suffix}\n")
        else:
            failed = True
            sys.stdout.write(f"FAIL\t{pkg}{suffix}\n")
        sys.stdout.flush()
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
