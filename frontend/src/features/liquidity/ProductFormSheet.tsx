import { ReconciliationService } from "@/queries/reconciliation";
import { callService } from "@/lib/wails";
import type { ReconciliationLink } from "../../../bindings/github.com/waltwang/nestworth-go/internal/domain/models";
import type { ProductPreview as ReconciliationProductPreview } from "../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/reconciliation/models";
import { DepositFields } from "./DepositFields";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/select";
import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { defaultProductPolicy, emptyTerms, policyForTerms } from "@/features/liquidity/productPolicy";
import { displayError } from "@/lib/display";
import { formatAmount } from "@/lib/money";
import { useAccountValuations } from "@/queries/accounts";
import { useHistoryOrigin } from "@/queries/history";
import {
  usePreviewProductOperation,
  useRecordProductOperation
} from "@/queries/liquidity";
import { useSupportedCurrencies } from "@/queries/settings";
import { type ComponentProps, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { ProductPolicyInput, ProductTermsInput } from "../../../bindings/github.com/waltwang/nestworth-go/internal/application/models";
import type { ProductCommandRequest } from "../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/liquidity/models";
import { ProductPolicyFields, ProductTermsFields } from "./ProductFields";
import { ProductPreview } from "./ProductPreview";
import { ProductTimeFields, type ProductLocalTime } from "./ProductTimeFields";
import { useReviewedCommand } from "./useReviewedCommand";


export function ProductFormSheet({
  accountId,
  currency: defaultCurrency,
  accountName,
  cashAmount,
  open,
  onOpenChange,
  finalFocus,
  reconciliationLink,
  onReconciliationPreview,
}: {
  reconciliationLink?: ReconciliationLink;
  onReconciliationPreview?: (preview:ReconciliationProductPreview)=>void;
  accountId: string;
  currency: string;
  cashAmount?: string;
  accountName?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  finalFocus?: ComponentProps<typeof SheetContent>["finalFocus"];
}) {
  const { t } = useTranslation();
  const preview = usePreviewProductOperation();
  const [linkedPreviewPending, setLinkedPreviewPending] = useState(false);
  // A controlled close can keep this component mounted; clear the prior request's UI state.
  const [lastOpen, setLastOpen] = useState(open);
  if (open !== lastOpen) {
    setLastOpen(open);
    if (!open) setLinkedPreviewPending(false);
  }
  const linkedPreviewSequence = useRef(0);
  const alive = useRef(true);
  useLayoutEffect(() => {
    if (!open) linkedPreviewSequence.current += 1;
  }, [open]);
  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; linkedPreviewSequence.current += 1; };
  }, []);
  const record = useRecordProductOperation();
  const [currency, setCurrency] = useState(defaultCurrency);
  const currencies = useSupportedCurrencies();
  const valuations = useAccountValuations();
  const accountValue = valuations.data?.find((item) => item.account.id === accountId);
  const cash = accountValue?.components?.filter((item) => !item.holdingId) ?? [];
  const selectedCash = accountValue ? (cash.find((item) => item.nativeCurrency === currency)?.nativeAmount ?? "0") : (currency === defaultCurrency ? cashAmount : undefined);
  const history = useHistoryOrigin();
  const [localTime, setLocalTime] = useState<ProductLocalTime>({});
  const [mode, setMode] = useState<"open" | "record_existing">("open");
  const [terms, setTerms] = useState<ProductTermsInput>(() => emptyTerms("term_deposit"));
  const [rules, setRules] = useState<ProductPolicyInput>(() => defaultProductPolicy(null));
  const [principal, setPrincipal] = useState("");
  const [currentValue, setCurrentValue] = useState("");
  const [totalCostBasis, setTotalCostBasis] = useState("");
  const [openingFee, setOpeningFee] = useState("0");
  const [cashExcludes, setCashExcludes] = useState(false);
  const [error, setError] = useState<string>();
  const [invalidField, setInvalidField] = useState<string>();
  const formRef = useRef<HTMLFieldSetElement>(null);
  useEffect(() => {
    if (!invalidField) return;
    const field = formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]');
    field?.closest("details")?.setAttribute("open", "");
    field?.focus();
  }, [invalidField, error]);
  const formError = (cause: unknown) => {
    setInvalidField((cause as { wireError?: { field?: string } })?.wireError?.field);
    setError(displayError(cause, t("availableFunds.loadError")));
  };
  const deposit = terms.kind === "term_deposit";
  const commandTerms = deposit && !terms.name.trim() ? { ...terms, name: t("availableFunds.termDeposit") } : terms;
  const policy = policyForTerms(commandTerms, rules);
  const command: ProductCommandRequest = mode === "open"
    ? { kind: "open", open: { accountId, currency, principal, openingFee, effectiveAt: "", ...localTime, terms: commandTerms, policy } }
    : { kind: "record_existing", recordExisting: { accountId, currency, principal, totalCostBasis: totalCostBasis || (deposit ? principal : ""), currentValue: currentValue || (deposit ? principal : ""), cashExcludesProduct: cashExcludes, effectiveAt: "", terms: commandTerms, policy } };
  const { reviewed, setReviewed } = useReviewedCommand(command);
  const recordedValues = <div className="flex flex-col gap-2">
    <Label htmlFor="product-value">{t("availableFunds.currentContractValue")}</Label>
    <Input id="product-value" inputMode="decimal" placeholder={deposit ? principal : undefined} aria-invalid={invalidField === "currentValue"} aria-describedby={invalidField === "currentValue" ? "product-form-error" : undefined} value={currentValue} onChange={(event) => setCurrentValue(event.target.value)} />
    <Label htmlFor="product-cost">{t("availableFunds.cost")}</Label>
    <Input id="product-cost" inputMode="decimal" placeholder={deposit ? principal : undefined} aria-invalid={invalidField === "totalCostBasis"} aria-describedby={invalidField === "totalCostBasis" ? "product-form-error" : undefined} value={totalCostBasis} onChange={(event) => setTotalCostBasis(event.target.value)} />
  </div>;
  return (
    <Sheet open={open} onOpenChange={(next) => {
      if (record.isPending) return;
      if (!next) { linkedPreviewSequence.current += 1; setLinkedPreviewPending(false); setReviewed(null); }
      onOpenChange(next);
    }}>
      <SheetContent size="lg" finalFocus={finalFocus} onChangeCapture={() => setReviewed(null)}>
        <SheetHeader>
          <SheetTitle>{t("availableFunds.addProduct")}</SheetTitle>
        </SheetHeader>
        <fieldset ref={formRef} disabled={record.isPending} className="flex min-w-0 flex-col gap-3">
        <Label htmlFor="product-currency">{t("availableFunds.contractCurrency")}</Label>
        <NativeSelect id="product-currency" value={currency} onChange={(e) => setCurrency(e.target.value)}>
          {[...new Set([defaultCurrency, ...(currencies.data ?? []), ...cash.map((item) => item.nativeCurrency)])].sort().map((code) => <option key={code} value={code}>{code}</option>)}
        </NativeSelect>
        <p className="text-sm">{t("availableFunds.targetAccount")}: {accountValue?.account.name ?? accountName ?? t("history.unknownAccount")}</p>
        <p className="text-sm">{t("availableFunds.cashAvailable", { currency, amount: selectedCash === undefined ? t("availableFunds.unknownAmount") : formatAmount(selectedCash, currency) })}</p>
        <Label htmlFor="product-mode">{t("availableFunds.entryMethod")}</Label>
        <NativeSelect id="product-mode" value={mode} onChange={(event) => setMode(event.target.value as "open" | "record_existing")}>
          <option value="open">{t("availableFunds.buyOpen")}</option>
          <option value="record_existing">{t("availableFunds.recordExisting")}</option>
        </NativeSelect>
        <p className="text-xs text-muted-foreground">{t(mode === "open" ? "availableFunds.depositOpenHelp" : "availableFunds.recordExistingHelp")}</p>
        <Label htmlFor="product-kind">{t("availableFunds.productType")}</Label>
        <NativeSelect id="product-kind" value={terms.kind} onChange={(event) => { setTerms({ ...emptyTerms(event.target.value as "term_deposit" | "locked_product"), name: terms.name, startOn: terms.startOn }); setRules(defaultProductPolicy(null)); }}>
          <option value="term_deposit">{t("availableFunds.termDeposit")}</option>
          <option value="locked_product">{t("availableFunds.lockedProduct")}</option>
        </NativeSelect>
        <Label htmlFor="product-principal">{t("availableFunds.principal")}</Label>
        <Input inputMode="decimal" aria-invalid={invalidField === "principal"} aria-describedby={invalidField === "principal" ? "product-form-error" : undefined} id="product-principal" value={principal} onChange={(event) => setPrincipal(event.target.value)} />
        {mode === "record_existing" && (
          <>
            {deposit ? <details className="rounded-lg border border-border p-3"><summary className="cursor-pointer text-sm">{t("availableFunds.depositRecordedValues")}</summary><div className="mt-3">{recordedValues}</div></details> : <fieldset className="flex flex-col gap-3 rounded-lg border border-border p-3">
              <legend className="px-1 font-medium">{t("availableFunds.productRecordedValues")}</legend>
              <p className="text-xs text-muted-foreground">{t("availableFunds.productRecordedValuesHelp")}</p>
              {recordedValues}
            </fieldset>}
            <label className="flex items-center gap-2 text-sm">
              <input aria-invalid={invalidField === "cashExcludesProduct"} aria-describedby={invalidField === "cashExcludesProduct" ? "product-form-error" : undefined} type="checkbox" checked={cashExcludes} onChange={(event) => setCashExcludes(event.target.checked)} />
              {t("availableFunds.cashExcludes")}
            </label>
          </>
        )}
        {deposit ? <DepositFields terms={terms} policy={policy} principal={principal} onTermsChange={setTerms} onPolicyChange={setRules} invalidField={invalidField} errorId="product-form-error" /> : <>
          <ProductTermsFields invalidField={invalidField} errorId="product-form-error" value={terms} onChange={setTerms} />
          <ProductPolicyFields value={policy} onChange={setRules} />
        </>}
        {mode === "open" && <details className="rounded-lg border border-border p-3">
          <summary className="cursor-pointer text-sm font-medium">{t("availableFunds.depositTransactionSettings")}</summary>
          <div className="mt-3 flex flex-col gap-2">
            <ProductTimeFields value={localTime} onChange={(next) => { setLocalTime(next); setReviewed(null); }} timezone={history.data?.timezone} />
            <Label htmlFor="opening-fee">{t("availableFunds.openingFee")}</Label>
            <Input id="opening-fee" inputMode="decimal" aria-invalid={invalidField === "openingFee"} aria-describedby={invalidField === "openingFee" ? "product-form-error" : undefined} value={openingFee} onChange={(event) => setOpeningFee(event.target.value)} />
          </div>
        </details>}
        </fieldset>
        {reviewed && <ProductPreview preview={reviewed} />}
        {error && <p id="product-form-error" role="alert" className="text-sm text-destructive">{error}</p>}
        <SheetFooter>
          <Button type="button" variant="outline" disabled={preview.isPending || record.isPending || linkedPreviewPending} onClick={() => {
            setError(undefined);
            setInvalidField(undefined);
            const required = [
              ["principal", principal, "principal"], ["name", commandTerms.name, "name"],
              ["startOn", terms.startOn, "startOn"],
              ...(terms.kind === "term_deposit" ? [["maturityOn", terms.maturityOn, "maturityOn"]] : []),
              ...(mode === "record_existing" && !deposit ? [["currentValue", currentValue, "currentContractValue"], ["totalCostBasis", totalCostBasis, "cost"]] : []),
            ].find(([, value]) => !value?.trim());
            if (required) {
              setInvalidField(required[0]!);
              setError(t("availableFunds.requiredField", { field: t(`availableFunds.${required[2]}`) }));
              return;
            }
            if (mode === "record_existing" && !cashExcludes) {
              setInvalidField("cashExcludesProduct");
              setError(t("availableFunds.confirmCashExcludes"));
              return;
            }
            if(reconciliationLink){
              const sequence = ++linkedPreviewSequence.current;
              setLinkedPreviewPending(true);
              void callService(()=>ReconciliationService.PreviewProductOperation({...command,reconciliationLink}))
                .then(value=>{ if (alive.current && open && sequence === linkedPreviewSequence.current) onReconciliationPreview?.(value); })
                .catch(cause=>{ if (alive.current && open && sequence === linkedPreviewSequence.current) formError(cause); })
                .finally(()=>{ if (alive.current && open && sequence === linkedPreviewSequence.current) setLinkedPreviewPending(false); });
            }
            else void preview.mutateAsync(command).then(setReviewed).catch(formError);
          }}>{t("availableFunds.preview")}</Button>
          <Button type="button" disabled={!reviewed || record.isPending} onClick={() => {
            if (!reviewed || record.isPending) {
              return;
            }
            setError(undefined);
            void record.mutateAsync({ command, mutationId: "", reviewedStateHash: reviewed.reviewedStateHash }).then(() => onOpenChange(false)).catch(formError);
          }}>{t("availableFunds.confirm")}</Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
