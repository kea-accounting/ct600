#!/usr/bin/env python3
"""Compare the printed CT600 form against the XML built from the same input.

Usage:
    compare_form_xml.py <form.html> <envelope.xml>

HMRC's return is the XML, but the document the declarant signs and sees is the
rendered form. If the two disagree, the company is signing figures it did not
file. This checks the whole-pound boxes the chain covers.
"""
import re
import sys
from pathlib import Path

from lxml import etree

CT = "http://www.govtalk.gov.uk/taxation/CT/5"

# form box id -> (description, XML xpath tail)
BOXES = [
    ("B155", "Trading profits", "ct:Income/ct:Trading/ct:Profits"),
    ("B160", "Trading losses brought forward", "ct:Income/ct:Trading/ct:LossesBroughtForward"),
    ("B165", "Net trading profits", "ct:Income/ct:Trading/ct:NetProfits"),
    ("B170", "Non-trading loan profits and gains", "ct:Income/ct:NonTradingLoanProfitsAndGains"),
    ("B235", "Profits before other deductions and reliefs", "ct:ProfitsBeforeOtherDeductions"),
    ("B295", "Total of deductions and reliefs", "ct:DeductionsAndReliefs/ct:Total"),
    ("B300", "Profits before donations and group relief", "ct:ChargesAndReliefs/ct:ProfitsBeforeDonationsAndGroupRelief"),
    ("B315", "Profits chargeable to Corporation Tax", "ct:ChargeableProfits"),
]


def form_box(html, box_id):
    """Read a rendered whole-pound box as an integer.

    renderCurrencyBoxes emits the pound sign, the integer digit boxes, a dot,
    and two hard-coded pence boxes. Only the digit boxes before the dot carry
    the figure, so the segment is cut at the dot and the pence discarded.
    """
    match = re.search(r'id="%s"[^>]*>(.*?)</div>\s*</div>' % box_id, html, re.S)
    if not match:
        return None
    segment = match.group(1).split('<strong class="input-box-dot')[0]
    digits = re.findall(r"<span>([^<]*)</span>", segment)
    text = "".join(d for d in digits if d not in ("\xa0", "&nbsp;", "&#163;", "£"))
    return int(text) if text else 0


def xml_box(root, path):
    """Read a box from the envelope; an absent element is a blank box, i.e. 0.

    Several boxes share a local name (Turnover/Total and DeductionsAndReliefs/
    Total), so the full path is used rather than a tag-name match.
    """
    nodes = root.xpath(
        "ct:CompanyTaxReturn/ct:CompanyTaxCalculation/" + path,
        namespaces={"ct": CT},
    )
    if not nodes:
        return 0
    return int(round(float((nodes[0].text or "0").strip() or 0)))


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)

    html = Path(sys.argv[1]).read_text()
    envelope = Path(sys.argv[2]).read_text()
    root = etree.fromstring(envelope.encode())

    mismatches = 0
    for box_id, label, path in BOXES:
        shown = form_box(html, box_id)
        filed = xml_box(root, path)
        status = "OK" if shown == filed else "MISMATCH"
        if shown != filed:
            mismatches += 1
        print("%-6s %-46s form=%-12s xml=%-12s %s" % (box_id, label, shown, filed, status))

    return 1 if mismatches else 0


if __name__ == "__main__":
    sys.exit(main())