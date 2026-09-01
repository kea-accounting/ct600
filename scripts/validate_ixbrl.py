#!/usr/bin/env python3
"""
validate_ixbrl.py – Arelle-based iXBRL round-trip validation + BeautifulSoup fallback extraction.

Usage:
    python scripts/validate_ixbrl.py <ixbrl_file> <expected_json>
"""

import argparse
import json
import sys

from bs4 import BeautifulSoup


def parse_args():
    parser = argparse.ArgumentParser()
    parser.add_argument("ixbrl_file")
    parser.add_argument("expected_json")
    return parser.parse_args()


def validate(ixbrl_file: str, expected: dict) -> bool:
    facts_by_local = {}
    arelle_errors = []

    # Optional Arelle validation - fail if there are errors.
    try:
        from arelle import Cntlr, ModelManager

        cntlr = Cntlr.Cntlr(logFileName="logToStdErr")
        model_manager = ModelManager.initialize(cntlr)
        model_xbrl = model_manager.load(ixbrl_file)

        errors = [e for e in model_xbrl.errors if e]
        if errors:
            print(f"XBRL validation errors ({len(errors)}):", file=sys.stderr)
            for e in errors:
                print(f"  {e}", file=sys.stderr)
            arelle_errors = errors

        for fact in model_xbrl.facts:
            local = None
            name_attr = fact.get("name")
            if name_attr:
                if ":" in name_attr:
                    local = name_attr.split(":", 1)[1]
                else:
                    local = name_attr
            elif (
                fact.qname is not None
                and getattr(fact.qname, "localName", None) is not None
            ):
                local = fact.qname.localName
            elif (
                fact.concept is not None
                and getattr(fact.concept, "name", None) is not None
            ):
                local = fact.concept.name

            if not local:
                continue

            val = fact.value
            if local in ["TaxReference", "UKCompaniesHouseRegisteredNumber"]:
                if isinstance(val, str):
                    val = val.strip()
            else:
                try:
                    if isinstance(val, str):
                        val_str = val.replace(",", "").strip()
                    else:
                        val_str = val
                    val = float(val_str)
                except (TypeError, ValueError):
                    if isinstance(val, str):
                        val = val.strip()
            facts_by_local.setdefault(local, []).append(val)
    except ImportError:
        pass  # Fine, fall back to BeautifulSoup fully

    # ALWAYS RUN BEAUTIFULSOUP FALLBACK TO CATCH ANYTHING ARELLE DROPS!
    with open(ixbrl_file, "r", encoding="utf-8") as f:
        html = f.read()

    soup = BeautifulSoup(html, "html.parser")

    # Extract numeric facts (nonFraction)
    for tag in soup.find_all(
        lambda t: t.name and t.name.lower().endswith("nonfraction")
    ):
        name_attr = tag.get("name", "")
        if ":" in name_attr:
            local = name_attr.split(":", 1)[1]
        else:
            local = name_attr
        if not local:
            continue

        raw_text = tag.get_text()
        val_clean = raw_text.replace(",", "").strip()
        try:
            parsed_val = float(val_clean)
        except (TypeError, ValueError):
            parsed_val = raw_text.strip()

        if local not in facts_by_local or parsed_val not in facts_by_local[local]:
            facts_by_local.setdefault(local, []).append(parsed_val)

    # Extract text facts (nonNumeric)
    for tag in soup.find_all(
        lambda t: t.name and t.name.lower().endswith("nonnumeric")
    ):
        name_attr = tag.get("name", "")
        if ":" in name_attr:
            local = name_attr.split(":", 1)[1]
        else:
            local = name_attr
        if not local:
            continue

        val_clean = tag.get_text().strip()
        if local not in facts_by_local or val_clean not in facts_by_local[local]:
            facts_by_local.setdefault(local, []).append(val_clean)

    ok = True

    for local_name, exp_vals in expected.items():
        vals = facts_by_local.get(local_name, [])
        if not vals:
            print(
                f"FAIL [{local_name}]: fact '{local_name}' not found in XBRL instance",
                file=sys.stderr,
            )
            ok = False
            continue

        if not isinstance(exp_vals, list):
            exp_vals = [exp_vals]

        for exp_val in exp_vals:
            found = False
            if isinstance(exp_val, (int, float)):
                if any(
                    isinstance(v, (int, float)) and abs(v - exp_val) < 0.5 for v in vals
                ):
                    found = True
            else:
                exp_str = str(exp_val).strip()
                if any(isinstance(v, str) and v == exp_str for v in vals):
                    found = True

            if isinstance(exp_val, bool):
                if any(
                    isinstance(v, str) and v.strip().lower() == str(exp_val).lower()
                    for v in vals
                ):
                    found = True
                elif any(isinstance(v, bool) and v == exp_val for v in vals):
                    found = True
                if found:
                    continue

            if not found:
                print(
                    f"FAIL [{local_name}]: expected {exp_val!r}, found {vals!r} for '{local_name}'",
                    file=sys.stderr,
                )
                ok = False

    if arelle_errors:
        print(
            f"\nArelle XBRL validation FAILED with {len(arelle_errors)} errors.",
            file=sys.stderr,
        )
        return False

    return ok


def main():
    args = parse_args()
    with open(args.expected_json, "r", encoding="utf-8") as f:
        expected = json.load(f)

    success = validate(args.ixbrl_file, expected)
    if success:
        print("All iXBRL checks passed.")
        sys.exit(0)
    else:
        print("One or more iXBRL checks FAILED.", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
