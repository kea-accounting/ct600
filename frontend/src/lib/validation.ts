import { z } from "zod";
import type { FieldIssue, WebCT600Request } from "@/lib/types";
import { supplementaryPages } from "@/lib/ct600-form";

function errIssue(field: string, box: string, message: string): FieldIssue {
  return { field, box, message };
}

function warnIssue(field: string, box: string, message: string): FieldIssue {
  return { field, box, message };
}

const todayIso = () => new Date().toISOString().slice(0, 10);

// HMRC's BankAccountDetails takes SortCode and AccountNumber as bare
// fixed-width digit strings; spaces and hyphens are display conventions only.
function isFixedDigits(value: string, width: number): boolean {
  const digits = value.replace(/[\s-]/g, "");
  return new RegExp(`^[0-9]{${width}}$`).test(digits);
}

// Map Zod issue paths to CT600 Box numbers
const boxMap: Record<string, string> = {
  utr: "2",
  "period.start": "3",
  "period.end": "4",
  "financials.profit_and_loss.turnover": "145",
  "ct600.income.tonnage_tax_profits": "200",
  "ct600.chargeable_gains.gross_chargeable_gains": "210",
  "ct600.chargeable_gains.allowable_losses_including_brought_forward": "215",
  "ct600.chargeable_gains.net_chargeable_gains": "220",
  "ct600.deductions_and_reliefs.losses_brought_forward_against_investment_income": "225",
  "ct600.deductions_and_reliefs.non_trade_deficits_brought_forward": "230",
  "ct600.deductions_and_reliefs.losses_on_unquoted_shares": "240",
  "ct600.deductions_and_reliefs.management_expenses": "245",
  "ct600.deductions_and_reliefs.capital_allowances_for_management": "255",
  "ct600.deductions_and_reliefs.non_trade_deficits_for_this_period": "260",
  "ct600.deductions_and_reliefs.carried_forward_non_trade_deficits": "263",
  "ct600.deductions_and_reliefs.non_trading_losses_on_intangible_fixed_assets": "265",
  "ct600.deductions_and_reliefs.trading_losses_of_this_or_later_period": "275",
  "ct600.deductions_and_reliefs.amounts_carried_back_from_later_periods_included": "280",
  "ct600.deductions_and_reliefs.trading_losses_carried_forward": "285",
  "ct600.deductions_and_reliefs.non_trade_capital_allowances": "290",
  "ct600.deductions_and_reliefs.qualifying_donations": "305",
  "ct600.deductions_and_reliefs.group_relief": "310",
  "ct600.deductions_and_reliefs.group_relief_for_carried_forward_losses": "312",
  "ct600.reliefs_and_deductions.double_taxation_relief": "450",
  "ct600.reliefs_and_deductions.cjrs_and_job_support_scheme_received": "471",
  "ct600.tax_reconciliation.tax_payable_on_loans_to_participators": "480",
  "ct600.tax_reconciliation.cfc_tax_payable": "490",
  "ct600.tax_reconciliation.supplementary_charge_payable": "505",
  "ct600.tax_reconciliation.coronavirus_support_schemes_overpayment_now_due": "526",
  "declarant.name": "975",
  "declarant.status": "950",
  "declarant.date": "980",
  "ct600.overpayments_and_repayments.nominated_person_status": "945",
  "ct600.overpayments_and_repayments.nominated_person_name": "955",
  "ct600.overpayments_and_repayments.nominated_person_address": "960",
  "ct600.overpayments_and_repayments.nominated_person_reference": "965",
  "ct600.overpayments_and_repayments.bank_details.bank_name": "920",
  "ct600.overpayments_and_repayments.bank_details.branch_sort_code": "925",
  "ct600.overpayments_and_repayments.bank_details.account_number": "930",
  "ct600.overpayments_and_repayments.bank_details.name_of_account": "935",
};

// Zod Schema for WebCT600Request
export const webCT600RequestSchema = z
  .object({
    company_number: z.string().min(1, "Company selection is required"),
    utr: z.string().regex(/^\d{10}$/, "UTR must be exactly 10 digits"),
    period: z.object({
      start: z
        .string()
        .min(1, "Accounting period start date is required")
        .refine((val) => val < todayIso(), { message: "Accounting period start date cannot be later than yesterday" }),
      end: z
        .string()
        .min(1, "Accounting period end date is required")
        .refine((val) => val <= todayIso(), { message: "Accounting period end date cannot be later than today" }),
    }),
    declarant: z
      .object({
        name: z.string().optional(),
        status: z.string().min(1, "Declarant status (e.g. Director) is required"),
        date: z.string().optional(),
      })
      .optional(),
    financials: z
      .object({
        profit_and_loss: z
          .object({
            turnover: z
              .number({ message: "Turnover is required to prepare the accounts" })
              .gte(0, "Turnover cannot be negative"),
            cost_of_sales: z.number().gte(0, "Cost of sales cannot be negative").optional(),
            staff_costs: z.number().gte(0, "Staff costs cannot be negative").optional(),
            depreciation: z.number().gte(0, "Depreciation cannot be negative").optional(),
            tax_charge: z.number().gte(0, "Tax charge cannot be negative").optional(),
          })
          .optional(),
        balance_sheet: z
          .object({
            fixed_assets: z.number().optional(),
            current_assets: z.number().optional(),
            creditors_within_one_year: z.number().optional(),
            creditors_after_one_year: z.number().optional(),
            share_capital: z.number().optional(),
            members_capital: z.number().optional(),
            profit_and_loss_account: z.number().optional(),
          })
          .optional(),
        expenses: z
          .object({
            directors_pension: z.number().gte(0).optional(),
            directors_remuneration: z.number().gte(0).optional(),
            bank_charges: z.number().gte(0).optional(),
            insurance: z.number().gte(0).optional(),
            travel_subsistence: z.number().gte(0).optional(),
            admin_expenses: z.number().gte(0).optional(),
            sundry_expenses: z.number().gte(0).optional(),
          })
          .optional(),
        income_breakdown: z
          .object({
            bank_building_society_interest: z.number().gte(0).optional(),
            other_interest_received: z.number().gte(0).optional(),
            uk_dividends_received: z.number().gte(0).optional(),
            overseas_dividends_non_exempt: z.number().gte(0).optional(),
            annual_payments_not_otherwise_charged: z.number().gte(0).optional(),
            uk_property_business_income: z.number().gte(0).optional(),
            sundry_other_income: z.number().gte(0).optional(),
          })
          .optional(),
      })
      .optional(),
    ct600: z
      .object({
        about_this_return: z
          .object({
            supplementary_pages: z.record(z.string(), z.boolean().optional()).optional(),
          })
          .optional(),
        income: z
          .object({
            tonnage_tax_profits: z.number().gte(0, "Tonnage tax profits cannot be negative").optional(),
            annual_payments_not_otherwise_charged: z.number().gte(0).optional(),
            non_exempt_dividends_from_non_uk_resident: z.number().gte(0).optional(),
            income_tax_deducted: z.number().gte(0).optional(),
            non_trading_gains_on_intangible_fixed_assets: z.number().gte(0).optional(),
            income_not_under_any_other_heading: z.number().gte(0).optional(),
          })
          .optional(),
        chargeable_gains: z
          .object({
            gross_chargeable_gains: z.number().gte(0, "Gross chargeable gains cannot be negative").optional(),
            allowable_losses_including_brought_forward: z.number().gte(0, "Allowable losses cannot be negative").optional(),
            net_chargeable_gains: z.number().gte(0).optional(),
          })
          .optional(),
        deductions_and_reliefs: z
          .object({
            losses_brought_forward_against_investment_income: z.number().gte(0, "Losses brought forward cannot be negative").optional(),
            non_trade_deficits_brought_forward: z.number().gte(0, "Non-trade deficits brought forward cannot be negative").optional(),
            losses_on_unquoted_shares: z.number().gte(0, "Losses on unquoted shares cannot be negative").optional(),
            management_expenses: z.number().gte(0, "Management expenses cannot be negative").optional(),
            capital_allowances_for_management: z.number().gte(0, "Capital allowances for management cannot be negative").optional(),
            non_trade_deficits_for_this_period: z.number().gte(0, "Non-trade deficits for this period cannot be negative").optional(),
            carried_forward_non_trade_deficits: z.number().gte(0, "Carried-forward non-trade deficits cannot be negative").optional(),
            non_trading_losses_on_intangible_fixed_assets: z.number().gte(0, "Non-trading losses on intangible assets cannot be negative").optional(),
            trading_losses_of_this_or_later_period: z.number().gte(0, "Trading losses claimed cannot be negative").optional(),
            amounts_carried_back_from_later_periods_included: z.boolean().optional(),
            trading_losses_carried_forward: z.number().gte(0, "Trading losses carried forward cannot be negative").optional(),
            non_trade_capital_allowances: z.number().gte(0, "Non-trade capital allowances cannot be negative").optional(),
            qualifying_donations: z.number().gte(0, "Qualifying donations cannot be negative").optional(),
            group_relief: z.number().gte(0, "Group relief cannot be negative").optional(),
            group_relief_for_carried_forward_losses: z.number().gte(0, "Group relief for carried-forward losses cannot be negative").optional(),
          })
          .optional(),
        reliefs_and_deductions: z
          .object({
            double_taxation_relief: z.number().gte(0, "Double taxation relief cannot be negative").optional(),
            underlying_rate_relief_claim: z.boolean().optional(),
            amount_carried_back_from_later_period: z.boolean().optional(),
            cjrs_and_job_support_scheme_received: z.number().gte(0).optional(),
            cjrs_and_job_support_scheme_entitlement: z.number().gte(0).optional(),
            cjrs_overpayment_already_assessed: z.number().gte(0).optional(),
          })
          .optional(),
        tax_reconciliation: z
          .object({
            tax_payable_on_loans_to_participators: z.number().gte(0).optional(),
            completed_box_a70: z.boolean().optional(),
            cfc_tax_payable: z.number().gte(0).optional(),
            supplementary_charge_payable: z.number().gte(0).optional(),
            coronavirus_support_schemes_overpayment_now_due: z.number().gte(0).optional(),
          })
          .optional(),
        declaration: z
          .object({
            name: z.string().min(1, "Declaration name is required"),
            date: z.string().min(1, "Declaration date is required"),
          })
          .optional(),
        overpayments_and_repayments: z
          .object({
            bank_details: z
              .object({
                bank_name: z.string().optional(),
                branch_sort_code: z.string().optional(),
                account_number: z.string().optional(),
                name_of_account: z.string().optional(),
                building_society_reference: z.string().optional(),
              })
              .optional(),
            nominated_person_status: z.string().optional(),
            nominated_person_name: z.string().optional(),
            nominated_person_address: z.string().optional(),
            nominated_person_reference: z.string().optional(),
          })
          .optional(),
      })
      .optional(),
  })
  .superRefine((data, ctx) => {
    // Period start/end ordering check (Rule a_N013.1: Box 35 should be on or after Box 30)
    if (data.period?.start && data.period?.end && data.period.end < data.period.start) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["period", "end"],
        message: "Accounting period end must be on or after the period start",
      });
    }

    // P&L turnover required
    if (data.financials?.profit_and_loss?.turnover === undefined) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["financials", "profit_and_loss", "turnover"],
        message: "Turnover is required to prepare the accounts",
      });
    }

    // Balance sheet required
    let bsFieldsSet = 0;
    if (data.financials?.balance_sheet) {
      const bs = data.financials.balance_sheet;
      for (const val of Object.values(bs)) {
        if (val !== undefined && val !== null) bsFieldsSet++;
      }
    }
    if (bsFieldsSet === 0) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["financials", "balance_sheet"],
        message: "At least one balance sheet figure is required to prepare the accounts",
      });
    }

    // Supplementary pages checks
    const pages = data.ct600?.about_this_return?.supplementary_pages;
    if (pages) {
      for (const pageDef of supplementaryPages) {
        if (pages[pageDef.key]) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ["ct600", "about_this_return", "supplementary_pages", pageDef.key],
            message: `Box ${pageDef.box}: supplementary page ${pageDef.label.split(" ")[0]} is required for this answer but cannot be filed by this service — untick it or file via an agent`,
          });
        }
      }
    }

    // Tonnage tax
    if (data.ct600?.income?.tonnage_tax_profits && data.ct600.income.tonnage_tax_profits > 0) {
      if (!pages?.ct600_f) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "income", "tonnage_tax_profits"],
          message: "Tonnage tax profits require supplementary page CT600F",
        });
      }
    }

    // Chargeable gains
    const cg = data.ct600?.chargeable_gains;
    if (cg) {
      const gross = cg.gross_chargeable_gains ?? 0;
      const losses = cg.allowable_losses_including_brought_forward ?? 0;
      if (losses > 0 && gross <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "chargeable_gains", "gross_chargeable_gains"],
          message: "Gross chargeable gains must be greater than 0 if allowable losses (box 215) are claimed",
        });
      }
      if (losses > gross) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "chargeable_gains", "allowable_losses_including_brought_forward"],
          message: `Allowable losses (£${losses.toFixed(2)}) cannot exceed gross chargeable gains (box 210: £${gross.toFixed(2)})`,
        });
      }
    }

    // Group relief
    const dr = data.ct600?.deductions_and_reliefs;
    if (dr?.group_relief && dr.group_relief > 0 && !pages?.ct600_c) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["ct600", "deductions_and_reliefs", "group_relief"],
        message: "Group relief requires supplementary page CT600C",
      });
    }
    if (dr?.group_relief_for_carried_forward_losses && dr.group_relief_for_carried_forward_losses > 0 && !pages?.ct600_c) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["ct600", "deductions_and_reliefs", "group_relief_for_carried_forward_losses"],
        message: "Group relief for carried-forward losses requires supplementary page CT600C",
      });
    }

    // CJRS (Rule a_F088.0 and a_F088.1)
    const rd = data.ct600?.reliefs_and_deductions;
    if (rd?.cjrs_and_job_support_scheme_received !== undefined) {
      const rec = rd.cjrs_and_job_support_scheme_received;
      const due = rd.cjrs_and_job_support_scheme_entitlement ?? 0;
      const assessed = rd.cjrs_overpayment_already_assessed ?? 0;
      if (rec < due + assessed) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "reliefs_and_deductions", "cjrs_and_job_support_scheme_received"],
          message: `Coronavirus scheme support received (£${rec.toFixed(2)}) must be at least support due plus overpayments already assessed (£${(due + assessed).toFixed(2)})`,
        });
      }
      if (data.ct600?.tax_reconciliation?.coronavirus_support_schemes_overpayment_now_due === undefined) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "tax_reconciliation", "coronavirus_support_schemes_overpayment_now_due"],
          message: "Coronavirus support schemes overpayment now due (box 526) must be present if CJRS support received (box 471) is present",
        });
      }
    }

    // Tax reconciliation
    const tr = data.ct600?.tax_reconciliation;
    if (tr?.tax_payable_on_loans_to_participators && tr.tax_payable_on_loans_to_participators > 0 && !pages?.ct600_a) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["ct600", "tax_reconciliation", "tax_payable_on_loans_to_participators"],
        message: "Tax payable on loans to participators requires supplementary page CT600A",
      });
    }

    // Declaration name, status & date
    if (!data.declarant?.name?.trim()) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["declarant", "name"],
        message: "Declaration name is required",
      });
    }
    if (!data.declarant?.status) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["declarant", "status"],
        message: "Declarant status (e.g. Director) is required",
      });
    }
    if (!data.declarant?.date) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ["declarant", "date"],
        message: "Declaration date is required",
      });
    }

    // Bank details
    const orp = data.ct600?.overpayments_and_repayments;
    let bankSet = false;
    if (orp?.bank_details) {
      const b = orp.bank_details;
      if (b.bank_name || b.branch_sort_code || b.account_number || b.name_of_account || b.building_society_reference) {
        bankSet = true;
      }
    }
    if (bankSet) {
      if (!orp?.nominated_person_status) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "nominated_person_status"],
          message: "Authority status is required when requesting a repayment to an external account",
        });
      }
      if (!orp?.nominated_person_name) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "nominated_person_name"],
          message: "Nominated person name is required when requesting a repayment to an external account",
        });
      }
      if (!orp?.nominated_person_address) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "nominated_person_address"],
          message: "Nominated person address is required when requesting a repayment to an external account",
        });
      }
      if (!orp?.nominated_person_reference) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "nominated_person_reference"],
          message: "Nominated person reference is required when requesting a repayment to an external account",
        });
      }
      // BankAccountDetails requires all four children together, with the two
      // numeric boxes as bare fixed-width digits.
      const bd = orp?.bank_details;
      if (!bd?.bank_name) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "bank_name"],
          message: "Bank name is required when requesting a repayment to an external account",
        });
      }
      if (!bd?.name_of_account) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "name_of_account"],
          message: "Name of account is required when requesting a repayment to an external account",
        });
      }
      if (!bd?.branch_sort_code) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "branch_sort_code"],
          message: "Branch sort code is required when requesting a repayment to an external account",
        });
      } else if (!isFixedDigits(bd.branch_sort_code, 6)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "branch_sort_code"],
          message: "Branch sort code must be 6 digits; spaces and hyphens are allowed",
        });
      }
      if (!bd?.account_number) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "account_number"],
          message: "Account number is required when requesting a repayment to an external account",
        });
      } else if (!isFixedDigits(bd.account_number, 8)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ["ct600", "overpayments_and_repayments", "bank_details", "account_number"],
          message: "Account number must be 8 digits; spaces and hyphens are allowed",
        });
      }
    }
  });

export function validateFilingClient(req: Partial<WebCT600Request>): {
  errors: FieldIssue[];
  warnings: FieldIssue[];
} {
  const errors: FieldIssue[] = [];
  const warnings: FieldIssue[] = [];

  const addWarn = (i: FieldIssue) => warnings.push(i);

  const result = webCT600RequestSchema.safeParse(req);
  if (!result.success) {
    for (const issue of result.error.issues) {
      const pathStr = issue.path.join(".");
      const box = boxMap[pathStr] ?? "";
      errors.push(errIssue(pathStr, box, issue.message));
    }
  }

  // Warnings
  const startStr = req.period?.start ?? "";
  const endStr = req.period?.end ?? "";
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

  const fin = req.financials;
  const turnover = fin?.profit_and_loss?.turnover;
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

  return { errors, warnings };
}

export function getIssuesForDomId(
  issues: FieldIssue[],
  domId: string
): FieldIssue[] {
  return issues.filter((issue) => {
    if (issue.field === "company_number" && domId === "wizard-company") return true;
    if (issue.field === "utr" && domId === "wizard-utr") return true;
    if (issue.field === "period.start" && domId === "period-start") return true;
    if (issue.field === "period.end" && domId === "period-end") return true;
    if (issue.field === "declarant.name" && domId === "declaration-name") return true;
    if (issue.field === "declarant.status" && domId === "declarant-status") return true;
    if (issue.field === "declarant.date" && domId === "ct600-declaration.date") return true;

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
