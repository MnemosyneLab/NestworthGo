import { RestoreBackupButton } from "@/features/backup/RestoreBackupButton";
import { useEffect, useState } from "react";
import { Controller, useFieldArray, useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useTranslation } from "react-i18next";
import { Plus, ShieldCheck, Sparkles, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/select";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { BrandLockup } from "@/components/brand/BrandLockup";
import { IconTile } from "@/components/ui/icon-tile";
import { useCompleteOnboarding } from "@/queries/household";
import { useSaveSettings, useSettings, useSupportedCurrencies } from "@/queries/settings";
import { useCatalog } from "@/queries/catalog";
import { languageOptionKey, setLanguage } from "@/i18n";
import { displayError } from "@/lib/display";
import { translateWailsError, type WireError } from "@/lib/wails";
import { resolvedTimeZone } from "@/lib/time";
import { localDateInTimeZone } from "@/features/history/historyStartDate";
import { Language } from "../../../bindings/github.com/waltwang/nestworth-go/internal/settings/models";

const onboardingSchema = z.object({
  householdName: z.string().trim().min(1),
  baseCurrency: z.string().length(3),
  memberNames: z
    .array(z.object({ name: z.string() }))
    .superRefine((rows, ctx) => {
      if (rows.every((row) => row.name.trim() === "")) {
        ctx.addIssue({ code: "custom", path: [] });
      }
    }),
});

type OnboardingFormValues = z.infer<typeof onboardingSchema>;

/**
 * OnboardingPage implements the "Household creation, base currency, first
 * Members" flow end to end through HouseholdService. Language is chosen here
 * so the form can be completed before Settings exists. An empty History Origin is created in the same onboarding transaction.
 */
export function OnboardingPage({ onCompleted }: { onCompleted?: () => void } = {}) {
  const { t } = useTranslation();
  const currencies = useSupportedCurrencies();
  const catalog = useCatalog();
  const settings = useSettings();
  const saveSettings = useSaveSettings();
  const completeOnboarding = useCompleteOnboarding(onCompleted);
  const [language, setLanguagePreference] = useState<Language>(settings.data?.language ?? Language.LanguageSystem);
  const [showHistoryDate, setShowHistoryDate] = useState(false);
  const [historyDate, setHistoryDate] = useState("");
  const historyTimezone = resolvedTimeZone(settings.data?.timezone);
  const today = localDateInTimeZone(historyTimezone);

  useEffect(() => {
    if (settings.data?.language) {
      // The settings query can resolve after this standalone page mounts.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setLanguagePreference(settings.data.language);
    }
  }, [settings.data?.language]);

  const applyLanguage = (next: Language) => {
    setLanguagePreference(next);
    setLanguage(next, settings.data?.systemLanguage);
    const current = settings.data;
    if (!current) {
      return;
    }
    saveSettings.mutate(
      { language: next },
      {
        onError: () => {
          setLanguagePreference(current.language);
          setLanguage(current.language, current.systemLanguage);
        },
      },
    );
  };

  const {
    register,
    control,
    getValues,
    handleSubmit,
    formState: { errors },
  } = useForm<OnboardingFormValues>({
    resolver: zodResolver(onboardingSchema),
    defaultValues: { householdName: "", baseCurrency: "CNY", memberNames: [{ name: "" }] },
  });
  const { fields, append, remove } = useFieldArray({ control, name: "memberNames" });

  const baseCurrency = useWatch({ control, name: "baseCurrency" });
  const currencyReady = Boolean(currencies.data?.includes(baseCurrency));
  const onSubmit = (values: OnboardingFormValues) => {
    if (completeOnboarding.isPending || !settings.data || !currencies.data?.includes(values.baseCurrency)) return;
    completeOnboarding.mutate(
      {
        householdName: values.householdName,
        baseCurrency: values.baseCurrency,
        memberNames: values.memberNames.map((member) => member.name.trim()).filter(Boolean),
        timezone: historyTimezone,
        ...(showHistoryDate && historyDate ? { historyStartDate: historyDate } : {}),
      },
    );
  };

  return (
    <main className="min-h-[100dvh] bg-[radial-gradient(60rem_30rem_at_10%_-10%,color-mix(in_oklab,var(--color-cat-1)_14%,transparent),transparent),radial-gradient(50rem_28rem_at_100%_0%,color-mix(in_oklab,var(--color-cat-5)_12%,transparent),transparent)] bg-background px-6 py-10 text-foreground sm:px-10 sm:py-16">
      <div className="mx-auto mb-6 flex w-full max-w-5xl items-center justify-end gap-2">
        <Label htmlFor="onboarding-language">{t("settings.language.language")}</Label>
        <NativeSelect
          id="onboarding-language"
          className="h-8 min-w-36 px-2 text-sm"
          value={language}
          disabled={saveSettings.isPending}
          onChange={(event) => applyLanguage(event.target.value as Language)}
        >
          {(catalog.data?.languages ?? []).map((option) => (
            <option key={option} value={option}>
              {t(`option.language.${languageOptionKey(option)}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="mx-auto grid w-full max-w-5xl gap-8 lg:grid-cols-[minmax(0,0.8fr)_minmax(360px,1fr)] lg:items-start">
        <section className="flex flex-col gap-5 pt-2 lg:pt-12">
          <BrandLockup />
          <div className="flex flex-col gap-3">
            <p className="text-sm font-medium text-primary">{t("onboarding.duration")}</p>
            <h1 className="max-w-lg text-3xl font-semibold tracking-tight sm:text-4xl">{t("onboarding.title")}</h1>
            <p className="max-w-xl text-base leading-7 text-muted-foreground">{t("onboarding.valueProposition")}</p>
          </div>
          <ul className="flex max-w-xl flex-col gap-3 text-sm leading-6 text-muted-foreground">
            <li className="flex items-start gap-3 rounded-2xl border border-border bg-card p-4 shadow-xs">
              <IconTile icon={ShieldCheck} tone={1} />
              <p className="pt-1">{t("onboarding.privacyNote")}</p>
            </li>
            <li className="flex items-start gap-3 rounded-2xl border border-border bg-card p-4 shadow-xs">
              <IconTile icon={Sparkles} tone={5} />
              <p className="pt-1">{t("onboarding.nextStep")}</p>
            </li>
          </ul>
          <section className="flex flex-col items-start gap-3 rounded-2xl border bg-card p-4" aria-label={t("onboarding.restoreTitle")}>
            <h2 className="font-semibold">{t("onboarding.restoreTitle")}</h2>
            <p className="text-sm text-muted-foreground">{t("onboarding.restoreHelp")}</p>
            <RestoreBackupButton onboarding disabled={completeOnboarding.isPending || saveSettings.isPending} />
          </section>
        </section>

        <Card className="w-full rounded-3xl shadow-lg">
          <CardHeader>
            <CardTitle>{t("onboarding.title")}</CardTitle>
            <CardDescription>{t("onboarding.description")}</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-5" aria-label={t("onboarding.formLabel")}>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="householdName">{t("onboarding.householdName")}</Label>
                <Input id="householdName" {...register("householdName")} autoFocus />
                <p className="text-xs leading-5 text-muted-foreground">{t("onboarding.householdHint")}</p>
                {errors.householdName && (
                  <p role="alert" className="text-xs text-destructive">
                    {t("error.validation.notEmpty")}
                  </p>
                )}
              </div>

              <div className="flex flex-col gap-1.5">
                <Label htmlFor="baseCurrency">{t("settings.household.baseCurrency")}</Label>
                <Controller name="baseCurrency" control={control} render={({ field }) => <NativeSelect
                  id="baseCurrency"
                  {...field}
                  disabled={!currencies.data?.length || completeOnboarding.isPending}
                >
                  {(currencies.data ?? []).map((currency) => (
                    <option key={currency} value={currency}>
                      {currency}
                    </option>
                  ))}
                </NativeSelect>} />
                <p className="text-xs leading-5 text-muted-foreground">{t("onboarding.baseCurrencyHint")}</p>
              </div>

              <div className="flex flex-col gap-2 rounded-xl border border-border p-4">
                <p className="text-sm font-medium">{t("onboarding.historicalStartHelp")}</p>
                <p className="text-xs text-muted-foreground">{t("onboarding.historicalTimezone", { timezone: historyTimezone })}</p>
                <Button type="button" variant="outline" size="sm" className="self-start"
                  aria-expanded={showHistoryDate} onClick={() => { if (showHistoryDate) setHistoryDate(""); setShowHistoryDate((shown) => !shown); }}>
                  {t(showHistoryDate ? "onboarding.historyUseToday" : "onboarding.historicalStart")}
                </Button>
                {showHistoryDate && (
                  <div className="flex flex-col gap-1.5">
                    <Label htmlFor="onboarding-history-date">{t("history.startDate")}</Label>
                    <DatePicker id="onboarding-history-date" value={historyDate || today || ""} today={today} onChange={setHistoryDate} />
                  </div>
                )}
              </div>

              <fieldset className="flex flex-col gap-2">
                <legend className="text-sm font-medium">{t("onboarding.members")}</legend>
                {fields.map((field, index) => (
                  <div key={field.id} className="flex items-center gap-2">
                    <Input
                      aria-label={t("onboarding.memberNameLabel", { index: index + 1 })}
                      {...register(`memberNames.${index}.name` as const)}
                      placeholder={t("onboarding.memberNamePlaceholder")}
                    />
                    {fields.length > 1 && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={() => remove(index)}
                        aria-label={t("onboarding.removeMember", { index: index + 1 })}
                        title={t("onboarding.removeMember", { index: index + 1 })}
                      >
                        <Trash2 className="size-4" aria-hidden="true" />
                      </Button>
                    )}
                  </div>
                ))}
                <p className="text-xs leading-5 text-muted-foreground">{t("onboarding.memberHint")}</p>
                {errors.memberNames && (
                  <p role="alert" className="text-xs text-destructive">
                    {t("error.onboarding.memberRequired")}
                  </p>
                )}
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    const names = getValues("memberNames");
                    const last = names[names.length - 1];
                    if (last && !last.name.trim()) {
                      return;
                    }
                    append({ name: "" });
                  }}
                  className="self-start"
                >
                  <Plus className="size-4" aria-hidden="true" /> {t("onboarding.addMember")}
                </Button>
              </fieldset>

              {currencies.isError && <p className="text-xs text-warning-foreground">{t("onboarding.currencyLoadError")}</p>}

              {settings.isError && <p role="alert" className="text-sm text-destructive">{displayError(settings.error, t("settings.saveError"))} <Button type="button" variant="outline" onClick={() => void settings.refetch()}>{t("common.retryAction")}</Button></p>}

              {saveSettings.isError && (
                <p role="alert" className="text-sm text-destructive">
                  {displayError(saveSettings.error, t("settings.saveError"))}
                </p>
              )}

              {completeOnboarding.isError && (
                <p role="alert" className="text-sm text-destructive">
                  {translateWailsError((completeOnboarding.error as Error & { wireError?: WireError }).wireError ?? { code: "internal", message: "" })}
                </p>
              )}

              <Button type="submit" disabled={completeOnboarding.isPending || !currencyReady || !settings.data || saveSettings.isPending}>
                {completeOnboarding.isPending ? t("common.pending") : t("onboarding.complete")}
              </Button>
            </form>
          </CardContent>
        </Card>
      </div>
    </main>
  );
}
