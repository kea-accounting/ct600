#!/usr/bin/env python3
"""
validate_ixbrl.py – Arelle-based iXBRL round-trip validation.

Usage:
    python scripts/validate_ixbrl.py <ixbrl_file> [--turnover <int>] [--current-assets <int>]

The script:
  1. Loads the iXBRL document with Arelle.
  2. Reports any XBRL validation errors/warnings.
  3. Extracts selected facts and asserts they match the sentinel values that
     were injected by the Go renderer in TestGenerateAccountsIXBRL.

Exit codes:
  0 – all checks passed
  1 – validation errors or fact-extraction failures
"""

import argparse
import sys

# Sentinel defaults must match sentinelAccountsView() in
# internal/service/renderer_accounts_ixbrl_test.go
SENTINEL_TURNOVER = 135506
SENTINEL_CURRENT_ASSETS = 88000
SENTINEL_NET_CURRENT_ASSETS = 68000
SENTINEL_EQUITY = 78000


def parse_args():
    parser = argparse.ArgumentParser(description="Validate an iXBRL document with Arelle")
    parser.add_argument("ixbrl_file", help="Path to the iXBRL (.xhtml) file to validate")
    parser.add_argument(
        "--turnover",
        type=int,
        default=SENTINEL_TURNOVER,
        help="Expected Turnover value (default: %(default)s)",
    )
    parser.add_argument(
        "--current-assets",
        type=int,
        default=SENTINEL_CURRENT_ASSETS,
        help="Expected CurrentAssets value (default: %(default)s)",
    )
    parser.add_argument(
        "--net-current-assets",
        type=int,
        default=SENTINEL_NET_CURRENT_ASSETS,
        help="Expected NetCurrentAssets value (default: %(default)s)",
    )
    parser.add_argument(
        "--equity",
        type=int,
        default=SENTINEL_EQUITY,
        help="Expected Equity value (default: %(default)s)",
    )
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
    # Build a map of localName -> list of numeric values for quick lookup.
    facts_by_local: dict[str, list] = {}
    for fact in model_xbrl.facts:
        if fact.concept is None or not getattr(fact.concept, "name", None):
            continue
        local = fact.concept.name  # e.g. "TurnoverRevenue"
        try:
            val = float(fact.value)
        except (TypeError, ValueError):
            continue
        facts_by_local.setdefault(local, []).append(val)

    ok = True
    checks = [
        ("TurnoverRevenue",          expected["turnover"],          "Turnover"),
        ("CurrentAssets",            expected["current_assets"],     "CurrentAssets"),
        ("NetCurrentAssetsLiabilities", expected["net_current_assets"], "NetCurrentAssets"),
        ("Equity",                   expected["equity"],             "Equity"),
    ]

    for local_name, exp_val, label in checks:
        vals = facts_by_local.get(local_name, [])
        if not vals:
            print(f"FAIL [{label}]: fact '{local_name}' not found in XBRL instance", file=sys.stderr)
            ok = False
            continue
        # Accept a match in any context (CY / PY)
        if not any(abs(v - exp_val) < 0.5 for v in vals):
            print(
                f"FAIL [{label}]: expected {exp_val}, found {vals} for '{local_name}'",
                file=sys.stderr,
            )
            ok = False
        else:
            print(f"OK   [{label}]: {local_name} = {exp_val}")

    return ok


def main():
    args = parse_args()
    load_arelle()

    expected = {
        "turnover":          args.turnover,
        "current_assets":    args.current_assets,
        "net_current_assets": args.net_current_assets,
        "equity":            args.equity,
    }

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
