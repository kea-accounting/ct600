import type { FieldIssue, WebCT600Request } from "@/lib/types";
import { supplementaryPages } from "@/lib/ct600-form";

function errIssue(field: string, box: string, message: string): FieldIssue {
  return { field, box, message };
}

function warnIssue(field: string, box: string, message: string): FieldIssue {
  return { field, box, message };
}

export function validateFilingClient(req: Partial<WebCT600Request>): {
  errors: FieldIssue[];
  warnings: FieldIssue[];
} {
  const errors: FieldIssue[] = [];
  const warnings: FieldIssue[] = [];

  const addErr = (i: FieldIssue) => errors.push(i);
  const addWarn = (i: FieldIssue) => warnings.push(i);

  // --- Step 0: Company & Period ---
  if (!req.company_number) {
    addErr(errIssue("company_number", "", "Company selection is required"));
  }

  const utr = req.utr ?? "";
  if (!/^\d{10}$/.test(utr)) {
    addErr(errIssue("utr", "2", "UTR must be exactly 10 digits"));
  }

  const todayIso = new Date().toISOString().slice(0, 10);
  const startStr = req.period?.start ?? "";
  const endStr = req.period?.end ?? "";

  if (!startStr) {
    addErr(errIssue("period.start", "3", "Accounting period start date is required"));
  } else if (startStr > todayIso) {
    addErr(errIssue("period.start", "3", "Accounting period start date cannot be in the future"));
  }

  if (!endStr) {
    addErr(errIssue("period.end", "4", "Accounting period end date is required"));
  } else if (startStr && endStr && endStr <= startStr) {
    addErr(errIssue("period.end", "4", "Accounting period end must be after the period start"));
  } else if (endStr > todayIso) {
    addErr(errIssue("period.end", "4", "Accounting period end date cannot be in the future"));
  }

  if (startStr && endStr && endStr > startStr) {
    const startDate = new Date(startStr);
    const endDate = new Date(endStr);
    const diffDays = (endDate.getTime() - startDate.getTime()) / (1000 * 3600 * 24);
    if (diffDays > 366) {
      addWarn(
        warnIssue(
          "period.end",
          "4",
          "The accounting period is longer than 12 months; HMRC may require two returns covering this period"
        )
      );
    }
  }

  // --- Step 1: Accounts / Financials ---
  const fin = req.financials;
  const turnover = fin?.profit_and_loss?.turnover;
  if (turnover === undefined || turnover === null) {
    addErr(errIssue("financials.profit_and_loss.turnover", "", "Turnover is required to prepare the accounts"));
  } else if (turnover < 0) {
    addErr(errIssue("financials.profit_and_loss.turnover", "", "Turnover cannot be negative"));
  }

  let bsFieldsSet = 0;
  if (fin?.balance_sheet) {
    const bs = fin.balance_sheet;
    const bsKeys: (keyof typeof bs)[] = [
      "fixed_assets",
      "current_assets",
      "creditors_within_one_year",
      "creditors_after_one_year",
      "share_capital",
      "members_capital",
      "profit_and_loss_account",
    ];
    for (const key of bsKeys) {
      if (bs[key] !== undefined && bs[key] !== null) {
        bsFieldsSet++;
      }
    }
  }
  if (bsFieldsSet === 0) {
    addErr(errIssue("financials.balance_sheet", "", "At least one balance sheet figure is required to prepare the accounts"));
  }

  if (fin?.balance_sheet) {
    const bs = fin.balance_sheet;
    const fixedAssets = bs.fixed_assets ?? 0;
    const currentAssets = bs.current_assets ?? 0;
    const creditorsWithin = bs.creditors_within_one_year ?? 0;
    const creditorsAfter = bs.creditors_after_one_year ?? 0;
    const netAssets = fixedAssets + currentAssets - creditorsWithin - creditorsAfter;

    const shareCapital = bs.share_capital ?? 0;
    const membersCapital = bs.members_capital ?? 0;
    const plAccount = bs.profit_and_loss_account ?? 0;
    const equity = shareCapital + membersCapital + plAccount;

    const hasEquity = bs.share_capital !== undefined || bs.members_capital !== undefined || bs.profit_and_loss_account !== undefined;
    if (hasEquity && Math.abs(netAssets - equity) > 0.005) {
      addWarn(
        warnIssue(
          "financials.balance_sheet.share_capital",
          "",
          `Balance sheet does not balance: net assets (£${netAssets.toFixed(2)}) differ from capital and reserves (£${equity.toFixed(2)})`
        )
      );
    }

    if (Math.abs(netAssets) > 316000) {
      addWarn(
        warnIssue(
          "financials.balance_sheet.fixed_assets",
          "",
          "Balance sheet total exceeds £316k — above the micro-entity threshold; Companies House may reject micro-entity accounts"
        )
      );
    }
  }

  if (turnover !== undefined && turnover > 632000) {
    addWarn(
      warnIssue(
        "financials.profit_and_loss.turnover",
        "",
        "Turnover exceeds £632k — above the micro-entity threshold; Companies House may reject micro-entity accounts"
      )
    );
  }

  // --- Step 2: CT600 Form & Supplementary Pages ---
  const ct = req.ct600;

  // Supplementary pages checks
  if (ct?.about_this_return?.supplementary_pages) {
    const pages = ct.about_this_return.supplementary_pages as Record<string, boolean | undefined>;
    for (const pageDef of supplementaryPages) {
      if (pages[pageDef.key]) {
        addErr(
          errIssue(
            `ct600.about_this_return.supplementary_pages.${pageDef.key}`,
            pageDef.box,
            `Box ${pageDef.box}: supplementary page ${pageDef.label.split(" ")[0]} is required for this answer but cannot be filed by this service — untick it or file via an agent`
          )
        );
      }
    }
  }

  if (ct) {
    // Tonnage tax
    if (ct.income?.tonnage_tax_profits && ct.income.tonnage_tax_profits > 0) {
      if (!ct.about_this_return?.supplementary_pages?.ct600_f) {
        addErr(errIssue("ct600.income.tonnage_tax_profits", "200", "Tonnage tax profits require supplementary page CT600F"));
      }
    }

    // Chargeable gains
    if (ct.chargeable_gains) {
      const cg = ct.chargeable_gains;
      const gross = cg.gross_chargeable_gains ?? 0;
      const losses = cg.allowable_losses_including_brought_forward ?? 0;
      if (gross < 0) {
        addErr(errIssue("ct600.chargeable_gains.gross_chargeable_gains", "210", "Gross chargeable gains cannot be negative"));
      }
      if (losses < 0) {
        addErr(errIssue("ct600.chargeable_gains.allowable_losses_including_brought_forward", "215", "Allowable losses cannot be negative"));
      }
      if (losses > 0 && gross <= 0) {
        addErr(errIssue("ct600.chargeable_gains.gross_chargeable_gains", "210", "Gross chargeable gains must be greater than 0 if allowable losses (box 215) are claimed"));
      }
      if (losses > gross) {
        addErr(errIssue("ct600.chargeable_gains.allowable_losses_including_brought_forward", "215", `Allowable losses (£${losses.toFixed(2)}) cannot exceed gross chargeable gains (box 210: £${gross.toFixed(2)})`));
      }
    }

    // Deductions and reliefs
    if (ct.deductions_and_reliefs) {
      const dr = ct.deductions_and_reliefs;
      if (dr.group_relief && dr.group_relief > 0) {
        if (!ct.about_this_return?.supplementary_pages?.ct600_c) {
          addErr(errIssue("ct600.deductions_and_reliefs.group_relief", "310", "Group relief requires supplementary page CT600C"));
        }
      }
      if (dr.group_relief_for_carried_forward_losses && dr.group_relief_for_carried_forward_losses > 0) {
        if (!ct.about_this_return?.supplementary_pages?.ct600_c) {
          addErr(errIssue("ct600.deductions_and_reliefs.group_relief_for_carried_forward_losses", "312", "Group relief for carried-forward losses requires supplementary page CT600C"));
        }
      }
    }

    // Coronavirus scheme support
    if (ct.reliefs_and_deductions) {
      const rd = ct.reliefs_and_deductions;
      if (rd.cjrs_and_job_support_scheme_received !== undefined && rd.cjrs_and_job_support_scheme_received !== null) {
        const rec = rd.cjrs_and_job_support_scheme_received;
        const due = rd.cjrs_and_job_support_scheme_entitlement ?? 0;
        const assessed = rd.cjrs_overpayment_already_assessed ?? 0;
        if (rec < due + assessed) {
          addErr(errIssue("ct600.reliefs_and_deductions.cjrs_and_job_support_scheme_received", "471", `Coronavirus scheme support received (£${rec.toFixed(2)}) must be at least support due plus overpayments already assessed (£${(due + assessed).toFixed(2)})`));
        }
      }
    }

    // Tax reconciliation
    if (ct.tax_reconciliation) {
      const tr = ct.tax_reconciliation;
      if (tr.tax_payable_on_loans_to_participators && tr.tax_payable_on_loans_to_participators > 0) {
        if (!ct.about_this_return?.supplementary_pages?.ct600_a) {
          addErr(errIssue("ct600.tax_reconciliation.tax_payable_on_loans_to_participators", "480", "Tax payable on loans to participators requires supplementary page CT600A"));
        }
      }
      if (tr.completed_box_a70 && (!tr.tax_payable_on_loans_to_participators || tr.tax_payable_on_loans_to_participators <= 0)) {
        addErr(errIssue("ct600.tax_reconciliation.tax_payable_on_loans_to_participators", "480", "Tax payable on loans to participators (box 480) must be present if CT600A relief due (box 485) is claimed"));
      }
      if (tr.cfc_tax_payable && tr.cfc_tax_payable > 0) {
        if (!ct.about_this_return?.supplementary_pages?.ct600_b) {
          addErr(errIssue("ct600.tax_reconciliation.cfc_tax_payable", "490", "CFC tax payable requires supplementary page CT600B"));
        }
      }
      if (tr.supplementary_charge_payable && tr.supplementary_charge_payable > 0) {
        if (!ct.about_this_return?.supplementary_pages?.ct600_i) {
          addErr(errIssue("ct600.tax_reconciliation.supplementary_charge_payable", "505", "Supplementary charge payable requires supplementary page CT600I"));
        }
      }
    }
  }

  // --- Step 3: Declaration & Declarant ---
  if (!req.declarant?.status) {
    addErr(errIssue("declarant.status", "950", "Declarant status (e.g. Director) is required"));
  }

  const declName = ct?.declaration?.name ?? req.declarant?.name ?? "";
  if (!declName.trim()) {
    addErr(errIssue("ct600.declaration.name", "975", "Declaration name is required"));
  }

  const declDate = ct?.declaration?.date ?? "";
  if (!declDate) {
    addErr(errIssue("ct600.declaration.date", "980", "Declaration date is required"));
  }

  // --- Step 4: Bank details & Nominated Person ---
  const orp = ct?.overpayments_and_repayments;
  let bankSet = false;
  if (orp?.bank_details) {
    const b = orp.bank_details;
    if (b.bank_name || b.branch_sort_code || b.account_number || b.name_of_account || b.building_society_reference) {
      bankSet = true;
    }
  }
  if (bankSet) {
    if (!orp?.nominated_person_status) {
      addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_status", "945", "Authority status is required when requesting a repayment to an external account"));
    }
    if (!orp?.nominated_person_name) {
      addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_name", "955", "Nominated person name is required when requesting a repayment to an external account"));
    }
    if (!orp?.nominated_person_address) {
      addErr(errIssue("ct600.overpayments_and_repayments.nominated_person_address", "960", "Nominated person address is required when requesting a repayment to an external account"));
    }
  }

  return { errors, warnings };
}

/** Helper to filter issue messages by DOM/field ID. */
export function getIssuesForDomId(
  issues: FieldIssue[],
  domId: string
): FieldIssue[] {
  return issues.filter((issue) => {
    if (issue.field === "company_number" && domId === "wizard-company") return true;
    if (issue.field === "utr" && domId === "wizard-utr") return true;
    if (issue.field === "period.start" && domId === "period-start") return true;
    if (issue.field === "period.end" && domId === "period-end") return true;
    if (issue.field === "declarant.status" && domId === "declarant-status") return true;
    if (issue.field === "ct600.declaration.name" && domId === "declaration-name") return true;
    if (issue.field === "ct600.declaration.date" && domId === "ct600-declaration.date") return true;

    if (issue.field.startsWith("financials.profit_and_loss.")) {
      const key = issue.field.slice("financials.profit_and_loss.".length);
      if (domId === `pl-${key}`) return true;
    }
    if (issue.field.startsWith("financials.expenses.")) {
      const key = issue.field.slice("financials.expenses.".length);
      if (domId === `exp-${key}`) return true;
    }
    if (issue.field.startsWith("financials.income_breakdown.")) {
      const key = issue.field.slice("financials.income_breakdown.".length);
      if (domId === `ib-${key}`) return true;
    }
    if (issue.field === "financials.balance_sheet" && domId.startsWith("bs-")) return true;
    if (issue.field.startsWith("financials.balance_sheet.")) {
      const key = issue.field.slice("financials.balance_sheet.".length);
      if (domId === `bs-${key}`) return true;
    }
    if (issue.field.startsWith("ct600.")) {
      const path = issue.field.slice("ct600.".length);
      if (domId === `ct600-${path}`) return true;
    }
    return false;
  });
}
