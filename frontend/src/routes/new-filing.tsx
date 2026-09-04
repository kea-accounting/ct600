import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useForm, useStore } from "@tanstack/react-form";
import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  FileDownIcon,
  EyeIcon,
  LoaderCircleIcon,
  PrinterIcon,
  SendIcon,
  ShieldAlertIcon,
} from "lucide-react";
import { toast } from "sonner";
import { useEffect, useRef, useState, useMemo } from "react";

import {
  ApiError,
  deleteFiling,
  getFiling,
  listCompanies,
  prefillCompany,
  previewFiling,
  saveFilingDraft,
  submitFiling,
} from "@/lib/api";
import { authMeOptions } from "@/lib/queries";
import { buildFraudHeaders } from "@/lib/fraud-headers";
import {
  balanceSheetFields,
  declarantStatuses,
  expenseBreakdownFields,
  incomeBreakdownFields,
  profitAndLossFields,
  type NumberFieldDef,
} from "@/lib/financials";
import {
  buildCt600,
  ctSections,
  supplementaryPages,
  type CtField,
} from "@/lib/ct600-form";
import { validateFilingClient, getIssuesForDomId } from "@/lib/validation";
import type {
  BalanceSheet,
  Environment,
  FieldIssue,
  ExpenseBreakdown,
  IncomeBreakdown,
  Financials,
  PriorYear,
  ProfitAndLoss,
  WebCT600Request,
} from "@/lib/types";
import { SandboxBanner } from "@/components/sandbox-banner";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

const steps = [
  "Company",
  "Accounts",
  "Tax return",
  "Declaration",
  "Review & submit",
] as const;

const prefillPLKeys = ["turnover", "staff_costs", "tax_charge"] as const;
const prefillBSKeys = [
  "fixed_assets",
  "current_assets",
  "creditors_within_one_year",
  "creditors_after_one_year",
  "share_capital",
  "members_capital",
  "profit_and_loss_account",
] as const;

const priorBalanceSheetKeys = [
  "fixed_assets",
  "current_assets",
  "creditors_within_one_year",
  "creditors_after_one_year",
  "share_capital",
  "members_capital",
  "profit_and_loss_account",
] as const;

const priorProfitAndLossFields: NumberFieldDef[] = [
  { key: "turnover", label: "Turnover" },
  { key: "staff_costs", label: "Staff costs" },
  { key: "other_operating_expenses", label: "Other operating expenses" },
  { key: "other_income", label: "Other income" },
  { key: "tax_charge", label: "Tax charge" },
];
const priorProfitAndLossKeys = [
  "turnover",
  "staff_costs",
  "other_operating_expenses",
  "other_income",
  "tax_charge",
] as const;

const MICRO_ENTITY_TURNOVER_LIMIT = 632000;
const MICRO_ENTITY_BALANCE_SHEET_LIMIT = 316000;

function toNumber(value: string): number | undefined {
  const trimmed = value.trim();
  if (trimmed === "") return undefined;
  const parsed = Number(trimmed);
  return Number.isFinite(parsed) ? parsed : undefined;
}

function readPath(obj: unknown, path: string): unknown {
  let node: unknown = obj;
  for (const segment of path.split(".")) {
    if (node === null || typeof node !== "object") return undefined;
    node = (node as Record<string, unknown>)[segment];
  }
  return node;
}

function decodeBase64(base64: string): string {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return new TextDecoder().decode(bytes);
}

function applyPriorYearPrefill(
  existing: Record<string, string>,
  priorYear: PriorYear | undefined,
  keys: readonly string[],
): Record<string, string> {
  if (!priorYear) return existing;
  const source = priorYear as Record<string, number | null | undefined>;
  const next = { ...existing };
  for (const key of keys) {
    if ((next[key] ?? "").trim() !== "") continue;
    const value = source[key];
    if (value == null) continue;
    next[key] = String(value);
  }
  return next;
}

const explicitIssueTargets: Record<string, string> = {
  company_number: "wizard-company",
  utr: "wizard-utr",
  "period.start": "period-start",
  "period.end": "period-end",
  "declarant.status": "declarant-status",
  "credentials.government_gateway_id": "gw-id",
  "credentials.government_gateway_password": "gw-password",
};

function domIdForField(field: string): string | undefined {
  const explicit = explicitIssueTargets[field];
  if (explicit) return explicit;
  if (field.startsWith("financials.profit_and_loss.")) {
    return `pl-${field.slice("financials.profit_and_loss.".length)}`;
  }
  if (field.startsWith("financials.expenses.")) {
    return `exp-${field.slice("financials.expenses.".length)}`;
  }
  if (field.startsWith("financials.income_breakdown.")) {
    return `ib-${field.slice("financials.income_breakdown.".length)}`;
  }
  if (field === "financials.balance_sheet") return "bs-fixed_assets";
  if (field.startsWith("financials.balance_sheet.")) {
    return `bs-${field.slice("financials.balance_sheet.".length)}`;
  }
  if (field.startsWith("ct600."))
    return `ct600-${field.slice("ct600.".length)}`;
  return undefined;
}

function stepForField(field: string): number {
  if (
    field === "company_number" ||
    field === "utr" ||
    field === "period.start" ||
    field === "period.end"
  ) {
    return 0;
  }
  if (field.startsWith("financials.")) return 1;
  if (field.startsWith("declarant.")) return 2;
  if (field.startsWith("ct600.declaration")) return 3;
  if (field.startsWith("credentials.")) return 4;
  if (field.startsWith("ct600.")) return 2;
  return 4;
}

function MoneyInput({
  id,
  value,
  onChange,
  error,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
}) {
  return (
    <div className="grid gap-1">
      <div className="relative">
        <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
          £
        </span>
        <Input
          id={id}
          type="number"
          step="0.01"
          inputMode="decimal"
          placeholder="0.00"
          className={cn("pl-7", error && "border-destructive focus-visible:ring-destructive")}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      </div>
      {error && <p className="text-destructive text-xs font-medium">{error}</p>}
    </div>
  );
}

function CalcDisplay({
  field,
  values,
}: {
  field: CtField;
  values: Record<string, string>;
}) {
  const toNum = (v: string | undefined) => {
    const t = (v ?? "").trim();
    if (t === "") return undefined;
    const n = Number(t);
    return Number.isFinite(n) ? n : undefined;
  };
  const left = toNum(values[field.calc?.left ?? ""]);
  const right = toNum(values[field.calc?.right ?? ""]);
  const computed =
    left === undefined && right === undefined
      ? ""
      : ((left ?? 0) - (right ?? 0)).toLocaleString("en-GB", {
          minimumFractionDigits: 2,
          maximumFractionDigits: 2,
        });
  return (
    <div className="relative">
      <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
        £
      </span>
      <Input
        id={`ct600-${field.path}`}
        readOnly
        tabIndex={-1}
        className="bg-muted/40 pl-7"
        value={computed}
        placeholder="0.00"
      />
    </div>
  );
}

interface FieldGridProps {
  fields: NumberFieldDef[];
  values: Record<string, string>;
  onChange: (key: string, value: string) => void;
  idPrefix: string;
  issues?: FieldIssue[];
  isReadOnly?: (key: string) => boolean;
  getReadOnlyValue?: (key: string) => string;
  getHint?: (key: string) => string | undefined;
}

function BoxTag({ box }: { box: string }) {
  return (
    <span
      title={`CT600 box ${box}`}
      className="bg-primary text-primary-foreground ml-1.5 inline-flex translate-y-[-1px] items-center rounded px-1.5 py-0.5 align-middle font-mono text-[10px] leading-none font-medium"
    >
      {box}
    </span>
  );
}

function FieldGrid({
  fields,
  values,
  onChange,
  idPrefix,
  issues = [],
  isReadOnly,
  getReadOnlyValue,
  getHint,
}: FieldGridProps) {
  return (
    <div className="grid gap-x-6 gap-y-5 sm:grid-cols-2">
      {fields.map((field) => {
        const readOnly = isReadOnly ? isReadOnly(field.key) : false;
        const value =
          readOnly && getReadOnlyValue
            ? getReadOnlyValue(field.key)
            : (values[field.key] ?? "");
        const hint =
          (readOnly && getHint ? getHint(field.key) : undefined) ??
          field.hint ??
          "";
        const domId = `${idPrefix}-${field.key}`;
        const fieldIssues = getIssuesForDomId(issues, domId);
        const errorMsg = fieldIssues[0]?.message;

        return (
          <div key={field.key} className="grid content-start gap-1.5">
            <Label
              htmlFor={domId}
              className={cn("min-h-10 text-sm leading-5 font-medium", errorMsg && "text-destructive")}
            >
              <span>
                {field.label}
                {field.box && <BoxTag box={field.box} />}
              </span>
            </Label>
            {readOnly ? (
              <div className="relative">
                <span className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm">
                  £
                </span>
                <Input
                  id={domId}
                  readOnly
                  tabIndex={-1}
                  className="bg-muted/40 pl-7"
                  value={value}
                  placeholder="0.00"
                />
              </div>
            ) : (
              <MoneyInput
                id={domId}
                value={value}
                onChange={(v) => onChange(field.key, v)}
                error={errorMsg}
              />
            )}
            <p className="text-muted-foreground min-h-4 text-xs">{hint}</p>
          </div>
        );
      })}
    </div>
  );
}

interface CtFieldRowProps {
  field: CtField;
  values: Record<string, string>;
  flags: Record<string, boolean>;
  issues?: FieldIssue[];
  onValue: (path: string, value: string) => void;
  onFlag: (path: string, checked: boolean) => void;
}

function CtFieldRow({
  field,
  values,
  flags,
  issues = [],
  onValue,
  onFlag,
}: CtFieldRowProps) {
  const id = `ct600-${field.path}`;
  const boxTag = field.box ? <BoxTag box={field.box} /> : null;
  const fieldIssues = getIssuesForDomId(issues, id);
  const errorMsg = fieldIssues[0]?.message;

  if (field.type === "bool") {
    return (
      <div className="grid gap-1">
        <label
          htmlFor={id}
          className={cn(
            "hover:bg-muted/40 flex cursor-pointer items-start gap-3 rounded-md border p-3 text-sm",
            errorMsg && "border-destructive bg-destructive/5"
          )}
        >
          <input
            id={id}
            type="checkbox"
            className="mt-0.5 size-4 accent-current"
            checked={Boolean(flags[field.path])}
            onChange={(e) => onFlag(field.path, e.target.checked)}
          />
          <span className="font-medium">
            {field.label}
            {boxTag}
          </span>
        </label>
        {errorMsg && <p className="text-destructive text-xs font-medium">{errorMsg}</p>}
      </div>
    );
  }

  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id} className={cn("min-h-10 text-sm leading-5 font-medium", errorMsg && "text-destructive")}>
        <span>
          {field.label}
          {boxTag}
        </span>
      </Label>
      {field.type === "calc" && field.calc ? (
        <CalcDisplay field={field} values={values} />
      ) : field.type === "number" ? (
        <MoneyInput
          id={id}
          value={values[field.path] ?? ""}
          onChange={(value) => onValue(field.path, value)}
          error={errorMsg}
        />
      ) : (
        <div className="grid gap-1">
          <Input
            id={id}
            type={field.type === "date" ? "date" : "text"}
            placeholder={field.type === "date" ? undefined : ""}
            value={values[field.path] ?? ""}
            className={cn(errorMsg && "border-destructive focus-visible:ring-destructive")}
            onChange={(e) => onValue(field.path, e.target.value)}
          />
          {errorMsg && <p className="text-destructive text-xs font-medium">{errorMsg}</p>}
        </div>
      )}
      <p className="text-muted-foreground min-h-4 text-xs">
        {field.hint ?? ""}
      </p>
    </div>
  );
}

export function NewFilingPage() {
  const navigate = useNavigate();
  const preselected = useSearch({ strict: false }) as {
    companyId?: string;
    draft?: string;
  };
  const draftIdFromUrl = preselected.draft ?? null;

  const companies = useQuery({
    queryKey: ["companies"],
    queryFn: listCompanies,
  });
  const queryClient = useQueryClient();

  const [step, setStep] = useState(() => {
    const s = Number.parseInt(
      new URLSearchParams(window.location.search).get("step") ?? "",
      10,
    );
    return Number.isInteger(s) && s >= 0 && s < steps.length ? s : 0;
  });

  const todayIso = new Date().toISOString().slice(0, 10);

  const form = useForm({
    defaultValues: {
      companyId: preselected.companyId ?? "",
      utr: "",
      periodStart: "",
      periodEnd: "",
      plValues: {} as Record<string, string>,
      expenseValues: {} as Record<string, string>,
      ibValues: {} as Record<string, string>,
      bsValues: {} as Record<string, string>,
      priorBsValues: {} as Record<string, string>,
      priorPlValues: {} as Record<string, string>,
      averageEmployees: "",
      ctValues: {} as Record<string, string>,
      ctFlags: {} as Record<string, boolean>,
      declarantName: "",
      declarantStatus: "",
      declarationDate: todayIso,
      environment: "sandbox" as Environment,
      gatewayId: "",
      gatewayPassword: "",
    },
  });

  // Server-side draft
  const [draftId, setDraftId] = useState<string | null>(draftIdFromUrl);
  const [hydratedDraftId, setHydratedDraftId] = useState<string | null>(null);

  // Step 4 — review & submit
  const me = useQuery(authMeOptions);
  const sandboxEnabled =
    me.data?.feature_flags?.includes("sandbox-submissions") ?? false;
  const [liveConfirmed, setLiveConfirmed] = useState(false);
  const [liveDialogOpen, setLiveDialogOpen] = useState(false);
  const [liveTyped, setLiveTyped] = useState("");

  const formValues = useStore(form.store, (state) => state.values);

  useEffect(() => {
    if (me.data && !sandboxEnabled && formValues.environment === "sandbox") {
      form.setFieldValue("environment", "live");
      setLiveConfirmed(false);
      setLiveTyped("");
    }
  }, [me.data, sandboxEnabled, formValues.environment, form]);

  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [previewHtml, setPreviewHtml] = useState<string | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);
  const previewFrameRef = useRef<HTMLIFrameElement | null>(null);
  const [serverIssues, setServerIssues] = useState<FieldIssue[]>([]);
  const [warnings, setWarnings] = useState<FieldIssue[]>([]);
  const [validatedSignature, setValidatedSignature] = useState<string | null>(
    null,
  );
  const pendingSignature = useRef<string | null>(null);

  const selectedCompany = companies.data?.find((c) => c.id === formValues.companyId);
  const [prefillAppliedForCompany, setPrefillAppliedForCompany] = useState<
    string | null
  >(null);

  const prefill = useQuery({
    queryKey: ["company-prefill", selectedCompany?.company_number],
    queryFn: async () => {
      const companyNumber = selectedCompany!.company_number;
      try {
        const data = await prefillCompany(companyNumber);
        return data;
      } catch (error) {
        console.error("[prefill] request failed", error);
        throw error;
      }
    },
    enabled: Boolean(selectedCompany?.company_number),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  const displayUtr =
    formValues.utr.trim() !== "" ? formValues.utr : (selectedCompany?.utr ?? "");

  const handleCompanyChange = (id: string) => {
    form.setFieldValue("companyId", id);
    form.setFieldValue("utr", "");
  };

  useEffect(() => {
    const companyNumber = selectedCompany?.company_number;
    if (!companyNumber) return;
    if (!prefill.data) return;
    if (prefillAppliedForCompany === companyNumber) return;

    const periodApplied =
      formValues.periodStart === "" &&
      formValues.periodEnd === "" &&
      Boolean(prefill.data.period?.start) &&
      Boolean(prefill.data.period?.end);
    if (periodApplied) {
      form.setFieldValue("periodStart", prefill.data.period!.start);
      form.setFieldValue("periodEnd", prefill.data.period!.end);
    }

    const plPrefilled = applyPriorYearPrefill(
      formValues.plValues,
      prefill.data.prior_year,
      prefillPLKeys,
    );
    const bsPrefilled = applyPriorYearPrefill(
      formValues.bsValues,
      prefill.data.prior_year,
      prefillBSKeys,
    );
    form.setFieldValue("plValues", plPrefilled);
    form.setFieldValue("bsValues", bsPrefilled);
    setPrefillAppliedForCompany(companyNumber);
  }, [
    formValues.periodEnd,
    formValues.periodStart,
    formValues.plValues,
    formValues.bsValues,
    prefill.data,
    prefillAppliedForCompany,
    selectedCompany?.company_number,
    form,
  ]);

  const draftQuery = useQuery({
    queryKey: ["filings", draftIdFromUrl],
    queryFn: () => getFiling(draftIdFromUrl!),
    enabled: draftIdFromUrl !== null,
    staleTime: Infinity,
    retry: false,
  });

  useEffect(() => {
    const filing = draftQuery.data;
    if (!filing || filing.status !== "DRAFT" || !filing.draft_data) return;
    if (hydratedDraftId === filing.filing_id) return;
    setHydratedDraftId(filing.filing_id);

    const d = filing.draft_data;
    form.setFieldValue("companyId", d.company_id ?? "");
    if (d.utr) form.setFieldValue("utr", d.utr);
    form.setFieldValue("periodStart", d.period?.start ?? "");
    form.setFieldValue("periodEnd", d.period?.end ?? "");

    const financials = d.financials ?? {};
    const pl = (financials.profit_and_loss ?? {}) as Record<string, unknown>;
    const nextPl: Record<string, string> = {};
    for (const field of profitAndLossFields) {
      if (pl[field.key] !== undefined && pl[field.key] !== null)
        nextPl[field.key] = String(pl[field.key]);
    }
    form.setFieldValue("plValues", nextPl);

    const expenses = (financials.expenses ?? {}) as Record<string, unknown>;
    const nextExpenses: Record<string, string> = {};
    for (const field of expenseBreakdownFields) {
      if (expenses[field.key] !== undefined && expenses[field.key] !== null) {
        nextExpenses[field.key] = String(expenses[field.key]);
      }
    }
    form.setFieldValue("expenseValues", nextExpenses);

    const income = (financials.income_breakdown ?? {}) as Record<
      string,
      unknown
    >;
    const nextIncome: Record<string, string> = {};
    for (const field of incomeBreakdownFields) {
      if (income[field.key] !== undefined && income[field.key] !== null) {
        nextIncome[field.key] = String(income[field.key]);
      }
    }
    form.setFieldValue("ibValues", nextIncome);

    const bs = (financials.balance_sheet ?? {}) as Record<string, unknown>;
    const nextBs: Record<string, string> = {};
    for (const field of balanceSheetFields) {
      if (bs[field.key] !== undefined && bs[field.key] !== null)
        nextBs[field.key] = String(bs[field.key]);
    }
    form.setFieldValue("bsValues", nextBs);

    const prior = bs.prior_year as Record<string, unknown> | undefined;
    const nextPriorBs: Record<string, string> = {};
    for (const key of priorBalanceSheetKeys) {
      if (prior?.[key] !== undefined && prior[key] !== null)
        nextPriorBs[key] = String(prior[key]);
    }
    form.setFieldValue("priorBsValues", nextPriorBs);

    const nextPriorPl: Record<string, string> = {};
    for (const key of priorProfitAndLossKeys) {
      if (prior?.[key] !== undefined && prior[key] !== null)
        nextPriorPl[key] = String(prior[key]);
    }
    form.setFieldValue("priorPlValues", nextPriorPl);

    if (
      financials.average_employees !== undefined &&
      financials.average_employees !== null
    ) {
      form.setFieldValue("averageEmployees", String(financials.average_employees));
    }

    const ct = d.ct600 ?? {};
    const nextCtValues: Record<string, string> = {};
    const nextCtFlags: Record<string, boolean> = {};
    for (const section of ctSections) {
      for (const field of section.fields) {
        const raw = readPath(ct, field.path);
        if (field.type === "bool") {
          if (raw === true) nextCtFlags[field.path] = true;
        } else if (raw !== undefined && raw !== null) {
          nextCtValues[field.path] = String(raw);
        }
      }
    }
    for (const page of supplementaryPages) {
      const ticked = readPath(
        ct,
        `about_this_return.supplementary_pages.${page.key}`,
      );
      if (ticked === true) nextCtFlags[`supplementary.${page.key}`] = true;
    }
    const savedDeclarationName = readPath(ct, "declaration.name");
    if (typeof savedDeclarationName === "string" && savedDeclarationName.trim() !== "") {
      nextCtValues["declaration.name"] = savedDeclarationName.trim();
    }
    form.setFieldValue("ctValues", nextCtValues);
    form.setFieldValue("ctFlags", nextCtFlags);

    const declarant = d.declarant;
    if (declarant?.name) form.setFieldValue("declarantName", declarant.name);
    if (declarant?.status) form.setFieldValue("declarantStatus", declarant.status);
    const declarationDateVal = readPath(ct, "declaration.date");
    if (typeof declarationDateVal === "string" && declarationDateVal.trim() !== "") {
      form.setFieldValue("declarationDate", declarationDateVal);
    }
    if (d.environment === "sandbox" || d.environment === "live")
      form.setFieldValue("environment", d.environment);

    toast.info("Draft loaded", {
      description: "Continue where you left off, then save or submit.",
    });
  }, [draftQuery.data, hydratedDraftId, form]);

  const handleEnvironmentChange = (value: Environment) => {
    form.setFieldValue("environment", value);
    if (value === "sandbox") {
      setLiveConfirmed(false);
      setLiveTyped("");
    }
  };

  const buildRequest = (): WebCT600Request => {
    if (!selectedCompany) throw new Error("No company selected");

    const expenses: ExpenseBreakdown = {};
    for (const field of expenseBreakdownFields) {
      const value = toNumber(formValues.expenseValues[field.key] ?? "");
      if (value !== undefined)
        (expenses as Record<string, number>)[field.key] = value;
    }

    const income: IncomeBreakdown = {};
    for (const field of incomeBreakdownFields) {
      const value = toNumber(formValues.ibValues[field.key] ?? "");
      if (value !== undefined)
        (income as Record<string, number>)[field.key] = value;
    }

    const pl: ProfitAndLoss = {};
    for (const field of profitAndLossFields) {
      const value = toNumber(formValues.plValues[field.key] ?? "");
      if (value !== undefined)
        (pl as Record<string, number>)[field.key] = value;
    }
    const bs: BalanceSheet = {};
    for (const field of balanceSheetFields) {
      const value = toNumber(formValues.bsValues[field.key] ?? "");
      if (value !== undefined)
        (bs as Record<string, number>)[field.key] = value;
    }
    const priorYear: PriorYear = {};
    for (const key of [...priorBalanceSheetKeys, ...priorProfitAndLossKeys]) {
      const value = toNumber(
        formValues.priorBsValues[key] ?? formValues.priorPlValues[key] ?? "",
      );
      if (value !== undefined)
        (priorYear as Record<string, number>)[key] = value;
    }
    if (Object.keys(priorYear).length > 0) bs.prior_year = priorYear;

    const financials: Financials = {};
    if (Object.keys(expenses).length > 0) financials.expenses = expenses;
    if (Object.keys(income).length > 0) financials.income_breakdown = income;
    if (Object.keys(pl).length > 0) financials.profit_and_loss = pl;
    if (Object.keys(bs).length > 0) financials.balance_sheet = bs;
    const employees = toNumber(formValues.averageEmployees);
    if (employees !== undefined)
      financials.average_employees = Math.round(employees);

    return {
      company_id: formValues.companyId,
      company_number: selectedCompany.company_number,
      utr: displayUtr,
      period: { start: formValues.periodStart, end: formValues.periodEnd },
      credentials: {
        government_gateway_id: formValues.gatewayId,
        government_gateway_password: formValues.gatewayPassword,
      },
      ...(formValues.declarantStatus
        ? {
            declarant: {
              ...(formValues.declarantName.trim()
                ? { name: formValues.declarantName.trim() }
                : {}),
              status: formValues.declarantStatus,
            },
          }
        : {}),
      ...(selectedCompany.address
        ? { address: selectedCompany.address }
        : prefill.data?.address
          ? { address: prefill.data.address }
          : {}),
      ...(selectedCompany.principal_activities
        ? { principal_activities: selectedCompany.principal_activities }
        : prefill.data?.principal_activities
          ? { principal_activities: prefill.data.principal_activities }
          : {}),
      ...(Object.keys(financials).length > 0 ? { financials } : {}),
      ct600: buildCt600(
        formValues.ctValues,
        formValues.ctFlags,
        selectedCompany.company_name,
        formValues.declarationDate,
      ),
      environment: formValues.environment,
      ...(formValues.environment === "live"
        ? ({ confirmation: "FILE_LIVE" } as const)
        : {}),
    };
  };

  // Instant client-side validation
  const clientValidation = useMemo(() => {
    try {
      if (!selectedCompany) return { errors: [], warnings: [] };
      const req = buildRequest();
      return validateFilingClient(req);
    } catch {
      return { errors: [], warnings: [] };
    }
  }, [
    formValues,
    displayUtr,
    selectedCompany,
  ]);

  // Combine client & server issues
  const allIssues = useMemo(() => {
    const combined = [...clientValidation.errors];
    for (const s of serverIssues) {
      if (!combined.some((c) => c.field === s.field && c.message === s.message)) {
        combined.push(s);
      }
    }
    return combined;
  }, [clientValidation.errors, serverIssues]);

  let requestSignature = "";
  try {
    requestSignature = JSON.stringify(buildRequest());
  } catch {
    // No company selected yet
  }

  const eligibilityWarnings: string[] = [];
  const turnoverValue = toNumber(formValues.plValues["turnover"] ?? "");
  if (
    turnoverValue !== undefined &&
    turnoverValue > MICRO_ENTITY_TURNOVER_LIMIT
  ) {
    eligibilityWarnings.push(
      `Turnover £${turnoverValue.toLocaleString("en-GB")} exceeds the micro-entity threshold of £${MICRO_ENTITY_TURNOVER_LIMIT.toLocaleString("en-GB")}.`,
    );
  }
  const fixedAssets = toNumber(formValues.bsValues["fixed_assets"] ?? "") ?? 0;
  const currentAssets = toNumber(formValues.bsValues["current_assets"] ?? "") ?? 0;
  const creditorsWithin =
    toNumber(formValues.bsValues["creditors_within_one_year"] ?? "") ?? 0;
  const netAssets = fixedAssets + currentAssets - creditorsWithin;
  if (netAssets > MICRO_ENTITY_BALANCE_SHEET_LIMIT) {
    eligibilityWarnings.push(
      `Balance sheet total £${netAssets.toLocaleString("en-GB")} exceeds the micro-entity threshold of £${MICRO_ENTITY_BALANCE_SHEET_LIMIT.toLocaleString("en-GB")}.`,
    );
  }

  const tickedSupplementaryPages = supplementaryPages.filter(
    (page) => formValues.ctFlags[`supplementary.${page.key}`],
  );

  const jumpToIssue = (issue: FieldIssue) => {
    setStep(stepForField(issue.field));
    window.setTimeout(() => {
      const id = domIdForField(issue.field);
      if (!id) return;
      const el = document.getElementById(id);
      if (!el) return;
      el.scrollIntoView({ behavior: "smooth", block: "center" });
      (el as HTMLElement).focus?.({ preventScroll: true });
    }, 60);
  };

  const previewMutation = useMutation({
    mutationFn: previewFiling,
    onSuccess: (data) => {
      const doc = decodeBase64(data.ixbrl);
      let validXml = false;
      try {
        const parsed = new DOMParser().parseFromString(doc, "application/xml");
        validXml = parsed.getElementsByTagName("parsererror").length === 0;
      } catch {
        validXml = false;
      }
      setPreviewUrl((prev) => {
        if (prev) URL.revokeObjectURL(prev);
        return validXml
          ? URL.createObjectURL(
              new Blob([doc], { type: "application/xhtml+xml" }),
            )
          : null;
      });
      setPreviewHtml(validXml ? null : doc);
      setPreviewOpen(true);
      setServerIssues([]);
      setWarnings(data.warnings ?? []);
      if (pendingSignature.current !== null)
        setValidatedSignature(pendingSignature.current);
    },
    onError: (error: Error) => {
      if (error instanceof ApiError && error.code === "validation_error") {
        setServerIssues(error.issues ?? []);
        setValidatedSignature(null);
        toast.error("Filing is not valid yet", {
          description: `${error.issues?.length ?? 0} field(s) need attention before submission.`,
        });
        return;
      }
      toast.error("Preview failed", { description: error.message });
    },
  });

  const submitMutation = useMutation({
    mutationFn: (vars: {
      request: WebCT600Request;
      idempotencyKey: string;
      fraudHeaders: Record<string, string>;
    }) =>
      submitFiling(vars.request, {
        idempotencyKey: vars.idempotencyKey,
        fraudHeaders: vars.fraudHeaders,
      }),
    onSuccess: (data) => {
      if (draftId !== null) void deleteFiling(draftId).catch(() => {});
      toast.success("Filing submitted");
      navigate({
        to: "/filings/$filingId",
        params: { filingId: data.filing_id },
      });
    },

    onError: (error: Error) => {
      if (error instanceof ApiError && error.code === "validation_error") {
        setServerIssues(error.issues ?? []);
        setValidatedSignature(null);
      }
      toast.error("Submission failed", { description: error.message });
    },
  });

  const saveDraftMutation = useMutation({
    mutationFn: (request: WebCT600Request) => saveFilingDraft(request, draftId),
    onSuccess: (data) => {
      setDraftId(data.filing_id);
      void queryClient.invalidateQueries({ queryKey: ["filings"] });
      toast.success("Draft saved", {
        description:
          "Your progress is stored — find it under Filings as a draft.",
      });
    },
    onError: (error: Error) => {
      toast.error("Could not save draft", { description: error.message });
    },
  });
  const handleSaveDraft = () => {
    let request: WebCT600Request;
    try {
      request = buildRequest();
    } catch (error) {
      toast.error("Could not save draft", {
        description:
          error instanceof Error ? error.message : "Invalid filing data",
      });
      return;
    }
    saveDraftMutation.mutate(request);
  };

  const handlePreview = () => {
    try {
      const base = buildRequest();
      pendingSignature.current = JSON.stringify(base);
      previewMutation.mutate({ ...base, dry_run: true });
    } catch (error) {
      pendingSignature.current = null;
      toast.error("Preview failed", {
        description:
          error instanceof Error ? error.message : "Invalid filing data",
      });
    }
  };

  const submitWithHeaders = async () => {
    let request: WebCT600Request;
    try {
      request = buildRequest();
    } catch (error) {
      toast.error("Submission failed", {
        description:
          error instanceof Error ? error.message : "Invalid filing data",
      });
      return;
    }

    const fraudHeaders = await buildFraudHeaders();
    submitMutation.mutate({
      request,
      idempotencyKey: crypto.randomUUID(),
      fraudHeaders,
    });
  };

  const handleSubmit = () => {
    if (formValues.environment === "sandbox" && !sandboxEnabled) {
      toast.error("Sandbox submissions are not enabled for this account");
      return;
    }
    if (formValues.environment === "live" && !liveConfirmed) {
      setLiveDialogOpen(true);
      return;
    }
    void submitWithHeaders();
  };

  const companyStepValid =
    formValues.companyId !== "" &&
    displayUtr.trim().length === 10 &&
    formValues.periodStart !== "" &&
    formValues.periodEnd !== "" &&
    formValues.periodEnd >= formValues.periodStart;

  const accountsStepValid =
    (formValues.plValues["turnover"] ?? "").trim() !== "" &&
    Object.values(formValues.bsValues).some((v) => v.trim() !== "");

  const taxStepValid = tickedSupplementaryPages.length === 0;

  const declarationStepValid =
    formValues.declarantStatus !== "" &&
    formValues.declarationDate.trim() !== "" &&
    (formValues.ctValues["declaration.name"] ?? "").trim() !== "";

  const otherIncomeSum = Object.values(formValues.ibValues).reduce<number>(
    (acc, v) => acc + (Number.parseFloat(v) || 0),
    0,
  );
  const otherChargesSum = [
    "bank_charges",
    "insurance",
    "travel_subsistence",
    "admin_expenses",
    "sundry_expenses",
  ].reduce<number>(
    (acc, key) => acc + (Number.parseFloat(formValues.expenseValues[key] ?? "") || 0),
    0,
  );
  const expenseTotal = Object.values(formValues.expenseValues).reduce<number>(
    (acc, v) => acc + (Number.parseFloat(v) || 0),
    0,
  );
  const missingForStep: Record<number, string[]> = {
    0: [
      ...(formValues.companyId === "" ? ["choose a company"] : []),
      ...(displayUtr.trim().length !== 10 ? ["enter the 10-digit UTR"] : []),
      ...(formValues.periodStart === "" ? ["pick a period start"] : []),
      ...(formValues.periodEnd === "" || formValues.periodEnd < formValues.periodStart
        ? ["pick a period end on or after the start"]
        : []),
    ],
    1: [
      ...((formValues.plValues["turnover"] ?? "").trim() === "" ? ["enter turnover"] : []),
      ...(Object.values(formValues.bsValues).every((v) => v.trim() === "")
        ? ["enter at least one balance sheet figure"]
        : []),
    ],
    2: [],
    3: [
      ...(formValues.declarantStatus === "" ? ["choose the declarant status"] : []),
      ...((formValues.ctValues["declaration.name"] ?? "").trim() === ""
        ? ["enter the declaration name"]
        : []),
    ],
  };

  const credentialsReady =
    formValues.gatewayId.trim() !== "" && formValues.gatewayPassword !== "";
  const draftValidated =
    validatedSignature !== null && validatedSignature === requestSignature;

  // Field issues per input
  const utrError = getIssuesForDomId(allIssues, "wizard-utr")[0]?.message;
  const startError = getIssuesForDomId(allIssues, "period-start")[0]?.message;
  const endError = getIssuesForDomId(allIssues, "period-end")[0]?.message;
  const declarantStatusError = getIssuesForDomId(allIssues, "declarant-status")[0]?.message;
  const declarantNameError = getIssuesForDomId(allIssues, "declaration-name")[0]?.message;
  const declarationDateError = getIssuesForDomId(allIssues, "ct600-declaration.date")[0]?.message;

  const stepContent =
    step === 0 ? (
      <Card>
        <CardHeader>
          <CardTitle>Company &amp; accounting period</CardTitle>
          <CardDescription>
            Choose the company to file for and the accounting period this return
            covers.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5 sm:col-span-2" id="wizard-company">
            <Label>Company</Label>
            <Select
              value={formValues.companyId}
              onValueChange={(v) => v !== null && handleCompanyChange(v)}
              items={(companies.data ?? []).map((company) => ({
                value: company.id,
                label: `${company.company_name} (${company.company_number})`,
              }))}
            >
              <SelectTrigger className="w-full">
                <SelectValue placeholder="Select a company" />
              </SelectTrigger>
              <SelectContent>
                {(companies.data ?? []).map((company) => (
                  <SelectItem key={company.id} value={company.id}>
                    {company.company_name} ({company.company_number})
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-4 sm:grid-cols-3 sm:col-span-2">
            <div className="grid content-start gap-1.5">
              <Label htmlFor="wizard-utr" className={cn(utrError && "text-destructive")}>UTR</Label>
              <Input
                id="wizard-utr"
                inputMode="numeric"
                maxLength={10}
                placeholder="10-digit UTR"
                className={cn(utrError && "border-destructive focus-visible:ring-destructive")}
                value={displayUtr}
                onChange={(e) =>
                  form.setFieldValue("utr", e.target.value.replace(/\D/g, ""))
                }
              />
              {utrError ? (
                <p className="text-destructive text-xs font-medium">{utrError}</p>
              ) : (
                <p className="text-muted-foreground min-h-4 text-xs">
                  Prefilled from the company record — confirm it is correct.
                </p>
              )}
            </div>
            <div className="grid content-start gap-1.5">
              <Label htmlFor="period-start" className={cn(startError && "text-destructive")}>Period start</Label>
              <Input
                id="period-start"
                type="date"
                className={cn(startError && "border-destructive focus-visible:ring-destructive")}
                value={formValues.periodStart}
                onChange={(e) => form.setFieldValue("periodStart", e.target.value)}
              />
              {startError && <p className="text-destructive text-xs font-medium">{startError}</p>}
            </div>
            <div className="grid content-start gap-1.5">
              <Label htmlFor="period-end" className={cn(endError && "text-destructive")}>Period end</Label>
              <Input
                id="period-end"
                type="date"
                className={cn(endError && "border-destructive focus-visible:ring-destructive")}
                value={formValues.periodEnd}
                onChange={(e) => form.setFieldValue("periodEnd", e.target.value)}
              />
              {endError && <p className="text-destructive text-xs font-medium">{endError}</p>}
            </div>
          </div>
          {selectedCompany?.company_number && (
            <p className="text-muted-foreground text-xs sm:col-span-2">
              {prefill.isFetching
                ? "Loading Companies House prefill data…"
                : prefill.isError
                  ? "Could not load optional Companies House prefill data."
                  : prefill.data?.prior_year || prefill.data?.period
                    ? "Companies House prefill applied where available."
                    : ""}
            </p>
          )}
        </CardContent>
      </Card>
    ) : step === 1 ? (
      <div className="space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>Profit &amp; loss</CardTitle>
            <CardDescription>
              All figures are optional; leave blank if not applicable.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGrid
              fields={profitAndLossFields}
              values={formValues.plValues}
              idPrefix="pl"
              issues={allIssues}
              onChange={(key, value) =>
                form.setFieldValue("plValues", (prev) => ({ ...prev, [key]: value }))
              }
            />
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Expense breakdown</CardTitle>
            <CardDescription>
              Expense lines shown in the computations section; all figures are
              optional.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGrid
              fields={expenseBreakdownFields}
              values={formValues.expenseValues}
              idPrefix="exp"
              issues={allIssues}
              onChange={(key, value) =>
                form.setFieldValue("expenseValues", (prev) => ({ ...prev, [key]: value }))
              }
            />
            <div className="mt-4 flex items-center justify-between border-t pt-3 text-sm">
              <span className="text-muted-foreground">
                Other charges (calculated from the lines above)
              </span>
              <span>
                £
                {otherChargesSum.toLocaleString("en-GB", {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })}
              </span>
            </div>
            <div className="mt-2 flex items-center justify-between border-t pt-3 text-sm font-medium">
              <span>Total expenses</span>
              <span>
                £
                {expenseTotal.toLocaleString("en-GB", {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })}
              </span>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Income breakdown</CardTitle>
            <CardDescription>
              Income lines shown in the computations section; all figures are
              optional.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGrid
              fields={incomeBreakdownFields}
              values={formValues.ibValues}
              idPrefix="ib"
              issues={allIssues}
              onChange={(key, value) =>
                form.setFieldValue("ibValues", (prev) => ({ ...prev, [key]: value }))
              }
            />
            <div className="mt-4 flex items-center justify-between border-t pt-3 text-sm font-medium">
              <span>Total income</span>
              <span>
                £
                {otherIncomeSum.toLocaleString("en-GB", {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })}
              </span>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Balance sheet</CardTitle>
            <CardDescription>
              Micro-entity (FRS 105) format: fixed assets, current assets less
              creditors, capital and reserves.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGrid
              fields={balanceSheetFields}
              values={formValues.bsValues}
              idPrefix="bs"
              issues={allIssues}
              onChange={(key, value) =>
                form.setFieldValue("bsValues", (prev) => ({ ...prev, [key]: value }))
              }
            />
            <Separator className="my-4" />
            <details className="rounded-md border p-3">
              <summary className="cursor-pointer text-sm font-medium">
                Prior-year comparatives
                <span className="text-muted-foreground ml-2 font-normal">
                  required for the comparative columns unless prefilled
                </span>
              </summary>
              <div className="mt-4 space-y-6">
                <div>
                  <p className="mb-3 text-sm font-medium">
                    Balance sheet (prior year)
                  </p>
                  <FieldGrid
                    fields={balanceSheetFields}
                    values={formValues.priorBsValues}
                    idPrefix="py-bs"
                    issues={allIssues}
                    onChange={(key, value) =>
                      form.setFieldValue("priorBsValues", (prev) => ({
                        ...prev,
                        [key]: value,
                      }))
                    }
                  />
                </div>
                <div>
                  <p className="mb-3 text-sm font-medium">
                    Profit &amp; loss (prior year)
                  </p>
                  <FieldGrid
                    fields={priorProfitAndLossFields}
                    values={formValues.priorPlValues}
                    idPrefix="py-pl"
                    issues={allIssues}
                    onChange={(key, value) =>
                      form.setFieldValue("priorPlValues", (prev) => ({
                        ...prev,
                        [key]: value,
                      }))
                    }
                  />
                </div>
              </div>
            </details>
            <Separator className="my-4" />
            <div className="grid gap-1.5 sm:max-w-xs">
              <Label htmlFor="avg-employees">
                Average number of employees (optional)
              </Label>
              <Input
                id="avg-employees"
                type="number"
                step="1"
                inputMode="numeric"
                value={formValues.averageEmployees}
                onChange={(e) =>
                  form.setFieldValue("averageEmployees", e.target.value)
                }
              />
            </div>
            {eligibilityWarnings.length > 0 && (
              <Alert className="mt-4 border-amber-500/60 text-amber-700">
                <AlertTitle>Above micro-entity size limits</AlertTitle>
                <AlertDescription>
                  <ul className="list-disc space-y-1 pl-4">
                    {eligibilityWarnings.map((warning) => (
                      <li key={warning}>{warning}</li>
                    ))}
                  </ul>
                  <p className="mt-2 text-xs">
                    You can still prepare this return, but Companies House may
                    reject micro-entity accounts above these thresholds.
                  </p>
                </AlertDescription>
              </Alert>
            )}
          </CardContent>
        </Card>
      </div>
    ) : step === 2 ? (
      <div className="space-y-4">
        <Card>
          <CardHeader>
            <CardTitle>CT600 form</CardTitle>
            <CardDescription>
              Expand only the sections that apply to this company. Every figure
              is optional until an answer makes it relevant; boxes are numbered
              exactly as on the paper form.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {ctSections.map((section) => {
              const questions = section.fields.filter((f) => f.type === "bool");
              const inputs = section.fields.filter((f) => f.type !== "bool");
              return (
                <details key={section.id} className="group rounded-lg border">
                  <summary className="flex cursor-pointer list-none items-center justify-between gap-2 rounded-lg px-4 py-3 text-sm font-medium hover:bg-muted/40 [&::-webkit-details-marker]:hidden">
                    {section.title}
                    <ChevronDownIcon className="text-muted-foreground size-4 shrink-0 transition-transform group-open:rotate-180" />
                  </summary>
                  <div className="border-t px-4 py-4">
                    <p className="text-muted-foreground mb-4 text-xs">
                      {section.description}
                    </p>
                    {inputs.length > 0 && (
                      <div className="grid gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
                        {inputs.map((field) => (
                          <CtFieldRow
                            key={field.path}
                            field={field}
                            values={formValues.ctValues}
                            flags={formValues.ctFlags}
                            issues={allIssues}
                            onValue={(path, value) =>
                              form.setFieldValue("ctValues", (prev) => ({
                                ...prev,
                                [path]: value,
                              }))
                            }
                            onFlag={(path, checked) =>
                              form.setFieldValue("ctFlags", (prev) => ({
                                ...prev,
                                [path]: checked,
                              }))
                            }
                          />
                        ))}
                        {section.id === "nominee_authority" && (
                          <div className="grid content-start gap-1.5">
                            <Label
                              htmlFor="declarant-name"
                              className="min-h-10 text-sm leading-5 font-medium"
                            >
                              Declarant name (optional)
                              <BoxTag box="970" />
                            </Label>
                            <Input
                              id="declarant-name"
                              value={formValues.declarantName}
                              onChange={(e) =>
                                form.setFieldValue("declarantName", e.target.value)
                              }
                            />
                          </div>
                        )}
                      </div>
                    )}
                    {questions.length > 0 && (
                      <div
                        className={cn(
                          "grid gap-3 sm:grid-cols-2",
                          inputs.length > 0 && "mt-5 border-t pt-4",
                        )}
                      >
                        {questions.map((field) => (
                          <CtFieldRow
                            key={field.path}
                            field={field}
                            values={formValues.ctValues}
                            flags={formValues.ctFlags}
                            issues={allIssues}
                            onValue={(path, value) =>
                              form.setFieldValue("ctValues", (prev) => ({
                                ...prev,
                                [path]: value,
                              }))
                            }
                            onFlag={(path, checked) =>
                              form.setFieldValue("ctFlags", (prev) => ({
                                ...prev,
                                [path]: checked,
                              }))
                            }
                          />
                        ))}
                      </div>
                    )}
                  </div>
                </details>
              );
            })}

            <details className="group rounded-lg border border-destructive/40">
              <summary className="flex cursor-pointer list-none items-center justify-between gap-2 px-4 py-3 text-sm font-medium hover:bg-muted/40 [&::-webkit-details-marker]:hidden">
                <span>
                  Supplementary pages
                  <span className="text-muted-foreground ml-2 font-normal">
                    group relief, chargeable gains detail, and other special
                    pages
                  </span>
                </span>
                <ChevronDownIcon className="text-muted-foreground size-4 shrink-0 transition-transform group-open:rotate-180" />
              </summary>
              <div className="border-t px-4 py-4">
                <div className="grid gap-3 sm:grid-cols-2">
                  {supplementaryPages.map((page) => {
                    const checked = Boolean(
                      formValues.ctFlags[`supplementary.${page.key}`],
                    );
                    return (
                      <label
                        key={page.key}
                        className={cn(
                          "flex cursor-pointer items-start gap-2 rounded-md border p-3 text-sm",
                          checked && "border-destructive bg-destructive/5",
                        )}
                      >
                        <input
                          id={`ct600-about_this_return.supplementary_pages.${page.key}`}
                          type="checkbox"
                          className="mt-0.5 size-4"
                          checked={checked}
                          onChange={(e) =>
                            form.setFieldValue("ctFlags", (prev) => ({
                              ...prev,
                              [`supplementary.${page.key}`]: e.target.checked,
                            }))
                          }
                        />
                        <span className="font-medium">
                          {page.label}
                          <BoxTag box={page.box} />
                        </span>
                      </label>
                    );
                  })}
                </div>
                {tickedSupplementaryPages.length > 0 && (
                  <Alert variant="destructive" className="mt-4">
                    <ShieldAlertIcon className="size-4" />
                    <AlertTitle>
                      Supplementary pages cannot be filed here
                    </AlertTitle>
                    <AlertDescription>
                      <ul className="list-disc space-y-1 pl-4">
                        {tickedSupplementaryPages.map((page) => (
                          <li key={page.key}>{page.label}</li>
                        ))}
                      </ul>
                      <p className="mt-2 text-xs">
                        Untick these to continue, or ask your accountant to file
                        the supplementary pages through HMRC's agent services.
                      </p>
                    </AlertDescription>
                  </Alert>
                )}
              </div>
            </details>
          </CardContent>
        </Card>
      </div>
    ) : step === 3 ? (
      <Card>
        <CardHeader>
          <CardTitle>Declaration</CardTitle>
          <CardDescription>
            The declarant signs the return on behalf of the company. By
            submitting you declare the information given is true and complete.
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <div className="grid content-start gap-1.5">
            <Label
              htmlFor="declaration-name"
              className={cn("min-h-10 text-sm leading-5 font-medium", declarantNameError && "text-destructive")}
            >
              Declaration name
              <BoxTag box="975" />
            </Label>
            <Input
              id="declaration-name"
              className={cn(declarantNameError && "border-destructive focus-visible:ring-destructive")}
              value={formValues.ctValues["declaration.name"] ?? ""}
              onChange={(e) =>
                form.setFieldValue("ctValues", (prev) => ({
                  ...prev,
                  "declaration.name": e.target.value,
                }))
              }
            />
            {declarantNameError && <p className="text-destructive text-xs font-medium">{declarantNameError}</p>}
          </div>
          <div className="grid content-start gap-1.5">
            <Label
              htmlFor="declarant-status"
              className={cn("min-h-10 text-sm leading-5 font-medium", declarantStatusError && "text-destructive")}
            >
              Declarant status
              <BoxTag box="985" />
            </Label>
            <Select
              value={formValues.declarantStatus}
              onValueChange={(v) => v !== null && form.setFieldValue("declarantStatus", v)}
              items={declarantStatuses.map((status) => ({
                value: status,
                label: status,
              }))}
            >
              <SelectTrigger id="declarant-status" className={cn("w-full", declarantStatusError && "border-destructive")}>
                <SelectValue placeholder="Select role" />
              </SelectTrigger>
              <SelectContent>
                {declarantStatuses.map((status) => (
                  <SelectItem key={status} value={status}>
                    {status}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {declarantStatusError && <p className="text-destructive text-xs font-medium">{declarantStatusError}</p>}
          </div>
          <div className="grid content-start gap-1.5">
            <Label
              htmlFor="ct600-declaration.date"
              className={cn("min-h-10 text-sm leading-5 font-medium", declarationDateError && "text-destructive")}
            >
              Declaration date
              <BoxTag box="980" />
            </Label>
            <Input
              id="ct600-declaration.date"
              type="date"
              className={cn(declarationDateError && "border-destructive focus-visible:ring-destructive")}
              value={formValues.declarationDate}
              onChange={(e) => form.setFieldValue("declarationDate", e.target.value)}
            />
            {declarationDateError && <p className="text-destructive text-xs font-medium">{declarationDateError}</p>}
          </div>
        </CardContent>
      </Card>
    ) : (
      <div className="space-y-6">
        {allIssues.length > 0 && (
          <Alert variant="destructive">
            <ShieldAlertIcon className="size-4" />
            <AlertTitle>
              {allIssues.length} field(s) need attention before submission
            </AlertTitle>
            <AlertDescription>
              <ul className="space-y-1">
                {allIssues.map((issue) => (
                  <li key={issue.field + issue.message}>
                    <button
                      type="button"
                      className="underline underline-offset-2 hover:no-underline"
                      onClick={() => jumpToIssue(issue)}
                    >
                      {issue.message}
                      {issue.box ? ` (box ${issue.box})` : ""}
                    </button>
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}
        {warnings.length > 0 && (
          <Alert className="border-amber-500/60 text-amber-700">
            <AlertTitle>Warnings (these do not block submission)</AlertTitle>
            <AlertDescription>
              <ul className="list-disc space-y-1 pl-4">
                {warnings.map((warning) => (
                  <li key={warning.field + warning.message}>
                    {warning.message}
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}

        <Card>
          <CardHeader>
            <CardTitle>Summary</CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1 text-sm">
              <dt className="text-muted-foreground">Company</dt>
              <dd>
                {selectedCompany
                  ? `${selectedCompany.company_name} (${selectedCompany.company_number})`
                  : "—"}
              </dd>
              <dt className="text-muted-foreground">UTR</dt>
              <dd className="font-mono">{displayUtr || "—"}</dd>
              <dt className="text-muted-foreground">Period</dt>
              <dd>
                {formValues.periodStart} to {formValues.periodEnd}
              </dd>
              <dt className="text-muted-foreground">Turnover</dt>
              <dd>{formValues.plValues["turnover"] ? `£${formValues.plValues["turnover"]}` : "—"}</dd>
              <dt className="text-muted-foreground">Declared by</dt>
              <dd>
                {(formValues.ctValues["declaration.name"] ?? "").trim() ||
                  formValues.declarantName ||
                  "—"}
                {formValues.declarantStatus ? `, ${formValues.declarantStatus}` : ""}
              </dd>
            </dl>
          </CardContent>
        </Card>

        <Card className={cn(formValues.environment === "live" && "border-destructive/60")}>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              Environment
              {formValues.environment === "live" && (
                <ShieldAlertIcon className="text-destructive size-4" />
              )}
            </CardTitle>
            <CardDescription>
              {sandboxEnabled
                ? "Sandbox sends a test return that HMRC will not process. Live files for real."
                : "Files for real with HMRC."}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            {sandboxEnabled ? (
              <Select
                value={formValues.environment}
                onValueChange={(v) =>
                  v !== null && handleEnvironmentChange(v as Environment)
                }
                items={[
                  { value: "sandbox", label: "Sandbox (test)" },
                  { value: "live", label: "Live (real submission)" },
                ]}
              >
                <SelectTrigger className="w-full sm:w-56">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="sandbox">Sandbox (test)</SelectItem>
                  <SelectItem value="live">Live (real submission)</SelectItem>
                </SelectContent>
              </Select>
            ) : (
              <p className="text-sm">Live (real submission)</p>
            )}
            {formValues.environment === "live" && (
              <div className="rounded-md border border-destructive/40 bg-destructive/5 p-3 text-sm">
                <p className="font-medium text-destructive">
                  You are about to file for real.
                </p>
                <p className="text-muted-foreground mt-1 text-xs">
                  Selecting Live means this return is sent to HMRC as a genuine
                  Company Tax Return. You will be asked to type{" "}
                  <span className="font-mono">FILE_LIVE</span> before
                  submitting.
                </p>
                {liveConfirmed && (
                  <p className="mt-2 text-xs font-medium text-emerald-700">
                    Live submission confirmed.
                  </p>
                )}
              </div>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Government Gateway credentials</CardTitle>
            <CardDescription>
              Used only to transmit this return. Kea never stores these
              credentials.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="gw-id">Government Gateway ID</Label>
              <Input
                id="gw-id"
                autoComplete="off"
                value={formValues.gatewayId}
                onChange={(e) => form.setFieldValue("gatewayId", e.target.value)}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="gw-password">Password</Label>
              <Input
                id="gw-password"
                type="password"
                autoComplete="new-password"
                value={formValues.gatewayPassword}
                onChange={(e) => form.setFieldValue("gatewayPassword", e.target.value)}
              />
            </div>
          </CardContent>
        </Card>

        {!draftValidated && (
          <p className="text-muted-foreground text-sm">
            Run a preview first — submission unlocks once the current draft
            passes HMRC validation.
          </p>
        )}
      </div>
    );

  const stepValid = [
    companyStepValid,
    accountsStepValid,
    taxStepValid,
    declarationStepValid,
  ][step];

  return (
    <div className="mx-auto max-w-5xl space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">
          New CT600 filing
        </h1>
        <p className="text-muted-foreground text-sm">
          Prepare and submit a Company Tax Return with accounts attached.
        </p>
      </div>
      {formValues.environment === "sandbox" && step === 4 && <SandboxBanner />}

      {/* Stepper */}
      <ol className="flex items-center gap-2">
        {steps.map((label, index) => (
          <li key={label} className="flex flex-1 items-center gap-2">
            <button
              type="button"
              onClick={() => index < step && setStep(index)}
              className={cn(
                "flex items-center gap-2 rounded-full px-3 py-1 text-sm font-medium transition-colors",
                index === step
                  ? "bg-primary text-primary-foreground"
                  : index < step
                    ? "bg-secondary text-secondary-foreground"
                    : "bg-muted text-muted-foreground",
              )}
            >
              <span
                className={cn(
                  "flex size-5 items-center justify-center rounded-full text-xs",
                  index === step
                    ? "bg-primary-foreground/20"
                    : "bg-background/40",
                )}
              >
                {index + 1}
              </span>
              {label}
            </button>
            {index < steps.length - 1 && (
              <div className="bg-border h-px flex-1" />
            )}
          </li>
        ))}
      </ol>

      {stepContent}

      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            onClick={() => setStep((s) => Math.max(0, s - 1))}
            disabled={step === 0}
          >
            <ChevronLeftIcon />
            Back
          </Button>
          <Button
            variant="ghost"
            onClick={handleSaveDraft}
            disabled={!selectedCompany || saveDraftMutation.isPending}
          >
            {saveDraftMutation.isPending ? (
              <LoaderCircleIcon className="animate-spin" />
            ) : (
              <FileDownIcon />
            )}
            {draftId === null ? "Save draft" : "Update draft"}
          </Button>
        </div>
        {step < steps.length - 1 &&
          !stepValid &&
          (missingForStep[step]?.length ?? 0) > 0 && (
            <p className="text-muted-foreground mr-auto text-sm">
              To continue: {missingForStep[step]!.join(", ")}.
            </p>
          )}

        {step < steps.length - 1 ? (
          <Button
            onClick={() => {
              setServerIssues([]);
              setStep((s) => Math.min(steps.length - 1, s + 1));
            }}
            disabled={!stepValid}
          >
            Continue
            <ChevronRightIcon />
          </Button>
        ) : (
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              onClick={handlePreview}
              disabled={previewMutation.isPending}
            >
              {previewMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <EyeIcon />
              )}
              Preview
            </Button>
            <Button
              variant={formValues.environment === "live" ? "destructive" : "default"}
              onClick={() => void handleSubmit()}
              disabled={
                previewMutation.isPending ||
                submitMutation.isPending ||
                !credentialsReady ||
                !draftValidated
              }
            >
              {submitMutation.isPending ? (
                <LoaderCircleIcon className="animate-spin" />
              ) : (
                <SendIcon />
              )}
              {formValues.environment === "live" ? "Submit to HMRC (live)" : "Submit"}
            </Button>
          </div>
        )}
      </div>

      <AlertDialog open={liveDialogOpen} onOpenChange={setLiveDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Confirm live submission</AlertDialogTitle>
            <AlertDialogDescription>
              This will file a real Company Tax Return with HMRC. Type{" "}
              <span className="font-mono font-semibold">FILE_LIVE</span> to
              confirm.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <Input
            value={liveTyped}
            onChange={(e) => setLiveTyped(e.target.value)}
            placeholder="FILE_LIVE"
            aria-label="Confirmation code"
          />
          <AlertDialogFooter>
            <AlertDialogCancel
              onClick={() => {
                setLiveTyped("");
              }}
            >
              Cancel
            </AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={liveTyped.trim() !== "FILE_LIVE"}
              onClick={async () => {
                setLiveConfirmed(true);
                setLiveDialogOpen(false);
                setLiveTyped("");
                await submitWithHeaders();
              }}
            >
              Confirm &amp; submit
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      <Dialog open={previewOpen} onOpenChange={setPreviewOpen}>
        <DialogContent className="flex h-[95vh] w-[96vw] max-w-[1600px] flex-col sm:max-w-[1600px]">
          <DialogHeader>
            <DialogTitle>Filing preview</DialogTitle>
            <DialogDescription>
              Generated iXBRL — exactly what will be submitted to HMRC. Use
              Print for a paper copy; the document carries its own A4 page
              breaks.
            </DialogDescription>
            <Button
              variant="outline"
              size="sm"
              className="absolute top-4 right-12"
              onClick={() => {
                previewFrameRef.current?.contentWindow?.print();
              }}
            >
              <PrinterIcon />
              Print
            </Button>
          </DialogHeader>
          <div className="min-h-0 flex-1 overflow-hidden rounded-md border bg-white shadow-sm">
            {(previewUrl !== null || previewHtml !== null) && (
              <iframe
                ref={previewFrameRef}
                sandbox={
                  previewUrl !== null
                    ? "allow-same-origin allow-modals allow-scripts"
                    : "allow-modals"
                }
                src={previewUrl ?? undefined}
                srcDoc={previewHtml ?? undefined}
                className="h-full w-full border-0 bg-white"
              />
            )}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
