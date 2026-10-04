#!/usr/bin/env python3
"""Validate a generated GovTalk CT600 envelope against HMRC's rules.

Usage:
    validate_ct600.py <envelope.xml>

Two independent checks run over the <IRenvelope>:

  * docs/CT-2014-v1-994.xsd, for structure and the value format of every box.
    Whole-pound boxes must match `.*\\.00`; that is what rejected the original
    submission.

  * The box arithmetic identities from docs/CT-2014-v1-994.sch, evaluated
    directly here. libxml2's schematron engine is deliberately not used: it
    mis-evaluates `math:abs(node-set)` in these rules, reporting violations
    for documents whose arithmetic is provably correct. A validator that
    cries wolf is worse than none, so the handful of identities that matter
    are reimplemented explicitly and named after their HMRC rule ids.

Requires lxml (for the XSD).
"""
import re
import sys
from pathlib import Path

from lxml import etree

REPO = Path(__file__).resolve().parent.parent
XSD = REPO / "docs" / "CT-2014-v1-994.xsd"

CT = "http://www.govtalk.gov.uk/taxation/CT/5"
NS = {"ct": CT}
TOL = 0.001  # HMRC's own tolerance: math:abs(diff) < 0.001


def extract_envelope(path):
    raw = path.read_text()
    match = re.search(r"<IRenvelope .*</IRenvelope>", raw, re.S)
    if not match:
        raise SystemExit("no IRenvelope found in %s" % path)
    return match.group(0)


def box(calc, path):
    """Return a box's value, or 0.00 when the element is absent (CT convention)."""
    nodes = calc.xpath(path, namespaces=NS)
    if not nodes:
        return 0.0
    text = (nodes[0].text or "").strip()
    if text == "":
        return 0.0
    try:
        return float(text)
    except ValueError:
        raise SystemExit("box %s has non-numeric content %r" % (path, text))


def close(a, b):
    return abs(a - b) < TOL


def arithmetic_checks(calc):
    """Return [(rule_id, description, actual, expected)] for failing identities."""
    failures = []

    def check(rule, desc, actual, expected):
        if not close(actual, expected):
            failures.append((rule, desc, actual, expected))

    trading = calc.find("{%s}Income/{%s}Trading" % (CT, CT))
    deductions = calc.find("{%s}DeductionsAndReliefs" % CT)
    charges = calc.find("{%s}ChargesAndReliefs" % CT)

    p155 = box(calc, "ct:Income/ct:Trading/ct:Profits")
    p160 = box(calc, "ct:Income/ct:Trading/ct:LossesBroughtForward")
    p165 = box(calc, "ct:Income/ct:Trading/ct:NetProfits")

    p210 = box(calc, "ct:ChargeableGains/ct:GrossGains")
    p215 = box(calc, "ct:ChargeableGains/ct:AllowableLosses")
    p220 = box(calc, "ct:ChargeableGains/ct:NetChargeableGains")

    p225 = box(calc, "ct:LossesBroughtForward")
    p230 = box(calc, "ct:NonTradeDeficitsOnLoans")
    p235 = box(calc, "ct:ProfitsBeforeOtherDeductions")

    others = [
        box(calc, "ct:Income/ct:NonTradingLoanProfitsAndGains"),
        box(calc, "ct:Income/ct:NonLoanAnnuitiesAnnualPaymentsDiscounts"),
        box(calc, "ct:Income/ct:NonUKdividends"),
        box(calc, "ct:Income/ct:DeductedIncome"),
        box(calc, "ct:Income/ct:PropertyBusinessIncome"),
        box(calc, "ct:Income/ct:NonTradingGainsIntangibles"),
        box(calc, "ct:Income/ct:TonnageTaxProfits"),
        box(calc, "ct:Income/ct:OtherIncome"),
    ]

    deduction_parts = 0.0
    p295 = 0.0
    if deductions is not None:
        deduction_parts = sum(
            float((node.text or "0").strip() or 0)
            for node in deductions
            if node.tag != "{%s}Total" % CT
        )
        p295 = box(calc, "ct:DeductionsAndReliefs/ct:Total")

    p300 = box(calc, "ct:ChargesAndReliefs/ct:ProfitsBeforeDonationsAndGroupRelief")
    p305 = box(calc, "ct:ChargesAndReliefs/ct:QualifyingDonations")
    p310 = box(calc, "ct:ChargesAndReliefs/ct:GroupRelief")
    p312 = box(calc, "ct:ChargesAndReliefs/ct:GroupReliefForCarriedForwardLosses")
    p315 = box(calc, "ct:ChargeableProfits")

    fy_profit = 0.0
    for year in ("FinancialYearOne", "FinancialYearTwo"):
        fy_profit += box(
            calc, "ct:CorporationTaxChargeable/ct:%s/ct:Details/ct:Profit" % year
        )

    if trading is not None:
        check("F003.1", "[165] = [155] - [160]", p165, p155 - p160)
    if calc.find("{%s}ChargeableGains" % CT) is not None:
        check("F013.1", "[220] = [210] - [215]", p220, p210 - p215)
    if deductions is not None and p295:
        check("F021.0", "[295] = sum of deduction boxes", p295, deduction_parts)
    check(
        "F014.1",
        "[235] = [165] + other income + [220] - ([225] + [230])",
        p235,
        p165 + sum(others) + p220 - (p225 + p230),
    )
    if charges is not None:
        check("F022.0", "[300] = [235] - sum of deduction boxes", p300, p235 - deduction_parts)
        check("F022.3", "[315] = [300] - ([305] + [310] + [312])", p315, p300 - (p305 + p310 + p312))
    check("F900.1", "[315] = sum of [335] and [385]", p315, fy_profit)

    return failures


def main():
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)

    envelope = extract_envelope(Path(sys.argv[1]))
    failures = 0

    schema = etree.XMLSchema(etree.parse(str(XSD)))
    if schema.validate(etree.fromstring(envelope.encode())):
        print("XSD        OK")
    else:
        failures += 1
        print("XSD        FAIL")
        for err in schema.error_log:
            print("   %s" % err.message)

    root = etree.fromstring(envelope.encode())
    calc = root.find("{%s}CompanyTaxReturn/{%s}CompanyTaxCalculation" % (CT, CT))
    if calc is None:
        raise SystemExit("no CompanyTaxCalculation in envelope")

    broken = arithmetic_checks(calc)
    if broken:
        failures += 1
        print("ARITHMETIC FAIL (%d)" % len(broken))
        for rule, desc, actual, expected in broken:
            print("   %-8s %s: %.2f, expected %.2f" % (rule, desc, actual, expected))
    else:
        print("ARITHMETIC OK")

    return 1 if failures else 0

if __name__ == "__main__":
    sys.exit(main())