#!/usr/bin/env python3
"""
validate_ixbrl.py – Arelle-based iXBRL round-trip validation.

Usage:
    python scripts/validate_ixbrl.py <ixbrl_file> <expected_json>

The script:
  1. Loads the iXBRL document with Arelle.
  2. Reports any XBRL validation errors/warnings.
  3. Loads the expected facts from the provided JSON file.
  4. Extracts facts from the iXBRL and asserts that all expected values
     are present for each specified concept.

Exit codes:
  0 – all checks passed
  1 – validation errors or fact-extraction failures
"""

import argparse
import json
import sys

def parse_args():
    parser = argparse.ArgumentParser(description="Validate an iXBRL document with Arelle")
    parser.add_argument("ixbrl_file", help="Path to the iXBRL (.xhtml) file to validate")
    parser.add_argument("expected_json", help="Path to the JSON file containing expected facts")
    return parser.parse_args()


def load_arelle():
    try:
        from arelle import Cntlr  # noqa: F401
        return True
    except ImportError:
        print("ERROR: arelle-release is not installed. Run: pip install arelle-release", file=sys.stderr)
        sys.exit(1)


def validate(ixbrl_file: str, expected: dict) -> bool:
    """Load and validate the iXBRL file with Arelle; return True on success."""
    from arelle import Cntlr, ModelManager

    cntlr = Cntlr.Cntlr(logFileName="logToStdErr")
    model_manager = ModelManager.initialize(cntlr)

    model_xbrl = model_manager.load(ixbrl_file)
    if model_xbrl is None:
        print(f"ERROR: Arelle could not load {ixbrl_file}", file=sys.stderr)
        return False

    # ── Validation errors ────────────────────────────────────────────────────
    errors = [e for e in model_xbrl.errors if e]
    if errors:
        print(f"XBRL validation errors ({len(errors)}):", file=sys.stderr)
        for err in errors:
            print(f"  {err}", file=sys.stderr)
        return False

    # ── Fact extraction ──────────────────────────────────────────────────────
    # Build a map of localName -> list of values for quick lookup.
    facts_by_local: dict[str, list] = {}
    for fact in model_xbrl.facts:
        if fact.concept is None or not getattr(fact.concept, "name", None):
            continue
        local = fact.concept.name  # e.g. "TurnoverRevenue"
        val = fact.value

        # Try to cast numeric, otherwise keep as string
        try:
            val = float(val)
        except (TypeError, ValueError):
            if isinstance(val, str):
                val = val.strip()

        facts_by_local.setdefault(local, []).append(val)

    ok = True

    for local_name, exp_vals in expected.items():
        vals = facts_by_local.get(local_name, [])
        if not vals:
            print(f"FAIL [{local_name}]: fact '{local_name}' not found in XBRL instance", file=sys.stderr)
            ok = False
            continue

        if not isinstance(exp_vals, list):
            exp_vals = [exp_vals]

        for exp_val in exp_vals:
            found = False
            if isinstance(exp_val, (int, float)):
                # Check for numeric match with tolerance
                if any(isinstance(v, (int, float)) and abs(v - exp_val) < 0.5 for v in vals):
                    found = True
            else:
                # Check for string match (exact match after stripping whitespace)
                exp_str = str(exp_val).strip()
                if any(isinstance(v, str) and v == exp_str for v in vals):
                    found = True

            if not found:
                print(
                    f"FAIL [{local_name}]: expected {exp_val!r}, found {vals!r} for '{local_name}'",
                    file=sys.stderr,
                )
                ok = False
            else:
                print(f"OK   [{local_name}]: found expected value {exp_val!r}")

    return ok


def main():
    args = parse_args()
    load_arelle()

    try:
        with open(args.expected_json, "r") as f:
            expected = json.load(f)
    except Exception as e:
        print(f"ERROR: Could not load expected JSON: {e}", file=sys.stderr)
        sys.exit(1)

    print(f"Validating: {args.ixbrl_file}")
    success = validate(args.ixbrl_file, expected)

    if success:
        print("All iXBRL checks passed.")
        sys.exit(0)
    else:
        print("One or more iXBRL checks FAILED.", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
