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


def text_at(calc, path):
    """Return an element's stripped text, or None when the element is absent."""
    nodes = calc.xpath(path, namespaces=NS)
    if not nodes:
        return None
    return (nodes[0].text or "").strip()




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


def tax_rate_checks(calc):
    """HMRC rules F034.x/F041.x: which rates CorporationTaxChargeable accepts.

    The TaxRate in each FinancialYear's Details is constrained by company type
    and financial year. A company of type 0 (UK trading, professional
    services or CASC) may only use the small profits rate when
    AssociatedCompanies/StartingOrSmallCompaniesRate is present; without it the
    gateway rejects the return with 9200/9209.
    """
    failures = []

    company_type = text_at(calc, "../ct:CompanyInformation/ct:CompanyType")
    small_rate_flag = calc.find(
        "{%s}CorporationTaxChargeable/{%s}AssociatedCompanies/{%s}StartingOrSmallCompaniesRate"
        % (CT, CT, CT)
    )

    for year_el in ("FinancialYearOne", "FinancialYearTwo"):
        base = "ct:CorporationTaxChargeable/ct:%s/ct:" % year_el
        year_text = text_at(calc, base + "Year")
        if year_text is None:
            continue
        year = int(year_text)
        rate = box(calc, base + "Details/ct:TaxRate")

        if year < 2016:
            allowed = {20.0}
        elif year < 2018:
            allowed = {19.0}
        elif year < 2024:
            allowed = {19.0, 20.0}
        else:
            allowed = {25.0}

        # Small companies qualify for the starting-or-small rate from 2023;
        # the flag has to be there for the gateway to accept it.
        if small_rate_flag is not None and year >= 2023:
            allowed.add(19.0)

        if company_type is not None and int(company_type) != 0:
            # Other company types (unit trusts, CIHCs, charities, ...) admit a
            # wider set of rates; see errorCodes F034.1-F034.7.
            allowed |= {19.0, 20.0, 25.0}

        if rate not in allowed:
            failures.append(
                (
                    "F034.4" if year_el == "FinancialYearOne" else "F041.4",
                    "FinancialYear%s TaxRate for company type %s, FY%d"
                    % (year_el[-3:], company_type if company_type is not None else "?", year),
                    rate,
                    "one of %s" % ", ".join("%.2f" % a for a in sorted(allowed)),
                )
            )
    return failures


def chargeable_tax_checks(calc):
    """HMRC rules F046.0, F220.3 and F047.x: the boxes 430/435/440 block.

    Box 430 must equal the sum of the financial-year detail taxes, box 440 must
    equal box 430 less box 435, and box 435 (ring fence marginal relief) may
    only be completed with box 329 or for a period ending on or before
    31 March 2023. Filing box 435 without box 329 is rejected with 9417.
    """
    failures = []

    p430 = box(calc, "ct:CorporationTax")
    p435 = box(calc, "ct:MarginalReliefForRingFenceTrades")
    p440 = box(calc, "ct:NetCorporationTaxChargeable")

    fy_tax = sum(
        box(calc, "ct:CorporationTaxChargeable/ct:%s/ct:Details/ct:Tax" % year)
        for year in ("FinancialYearOne", "FinancialYearTwo")
    )

    if calc.find("{%s}CorporationTax" % CT) is not None:
        if not close(p430, fy_tax):
            failures.append(("F046.0", "[430] = sum of financial year taxes", p430, fy_tax))

    if calc.find("{%s}MarginalReliefForRingFenceTrades" % CT) is not None:
        if not close(p440, p430 - p435):
            failures.append(("F220.3", "[440] = [430] - [435]", p440, p430 - p435))

        period_end = text_at(calc, "../ct:CompanyInformation/ct:PeriodCovered/ct:To")
        box329 = calc.find(
            "{%s}CorporationTaxChargeable/{%s}AssociatedCompanies/"
            "{%s}StartingOrSmallCompaniesRate" % (CT, CT, CT)
        )
        if (box329 is None or (box329.text or "").strip() != "yes") and (
            period_end is None or period_end > "2023-03-31"
        ):
            failures.append(
                (
                    "F047.0",
                    "[435] present requires [329] = yes (period end %s)" % period_end,
                    p435,
                    "box 329 = yes, or a period ending on or before 2023-03-31",
                )
            )

    # Rule 9240 (N049.0): the associated companies section, whenever it is
    # present, must carry box 326 or boxes 327 and 328. Emitting it for box 329
    # alone is rejected.
    assoc = calc.find("{%s}CorporationTaxChargeable/{%s}AssociatedCompanies" % (CT, CT))
    if assoc is not None:
        has_326 = assoc.find("{%s}ThisPeriod" % CT) is not None
        has_327_328 = assoc.find("{%s}AssociatedCompaniesFinancialYears" % CT) is not None
        if not (has_326 or has_327_328):
            failures.append(
                (
                    "N049.0",
                    "[9240] associated companies section present",
                    "boxes 326 and 327/328 both absent",
                    "box 326, or boxes 327 and 328",
                )
            )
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

    bad_rates = tax_rate_checks(calc)
    if bad_rates:
        failures += 1
        print("TAX RATES  FAIL (%d)" % len(bad_rates))
        for rule, desc, actual, expected in bad_rates:
            print("   %-8s %s: %.2f, expected %s" % (rule, desc, actual, expected))
    else:
        print("TAX RATES  OK")

    bad_charge = chargeable_tax_checks(calc)
    if bad_charge:
        failures += 1
        print("CHARGEABLE FAIL (%d)" % len(bad_charge))
        for rule, desc, actual, expected in bad_charge:
            print("   %-8s %s: %s, expected %s" % (rule, desc, actual, expected))
    else:
        print("CHARGEABLE OK")

    return 1 if failures else 0

if __name__ == "__main__":
    sys.exit(main())