import { useTranslation } from "react-i18next";
import { PageChrome } from "@/components/layout/PageChrome";
import { EmptyState, ErrorState, LoadingState } from "@/components/layout/PageState";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AnalysisFilterBar } from "@/features/insights/AnalysisFilterBar";
import { ChangeDriversTab } from "@/features/insights/ChangeDriversTab";
import { AssetTrendTab } from "@/features/insights/AssetTrendTab";
import { CategoriesTab } from "@/features/insights/CategoriesTab";
import { analysisRequest, currentMonthAwaitingClose, effectiveRange } from "@/features/insights/analysisRequest";
import { currentMonth } from "@/features/insights/calendar";
import { useAnalysisStore } from "@/stores/analysis";
import { useHistoryOrigin } from "@/queries/history";
import type { AnalysisNavigationContext, HistoryNavigationFilters } from "@/app/navigation";

export function AssetChangesPage({ onOpenHistory, onOpenReturnAnalysis }: { onOpenHistory?: (filters: HistoryNavigationFilters, activityId?: string, returnFocus?: HTMLElement) => void; onOpenReturnAnalysis?: (analysis: AnalysisNavigationContext, returnFocus?: HTMLElement) => void }) {
  const { t } = useTranslation();
  const session = useAnalysisStore();
  const setFilters = useAnalysisStore((state) => state.setFilters);
  const setAssetView = useAnalysisStore((state) => state.setAssetView);
  const reset = useAnalysisStore((state) => state.resetFilters);
  const clearAdditionalFilters = useAnalysisStore((state) => state.clearAdditionalFilters);
  const origin = useHistoryOrigin();
  const scope = session.scope ?? "portfolio";
  const visibleMonth = currentMonth(origin.data?.timezone);
  const range = effectiveRange(session, visibleMonth, origin.data?.timezone, origin.data?.startedAt);
  const request = analysisRequest(session, range.from, range.to);
  const scopeReady = scope === "portfolio" || Boolean(session.scopeId);
  const rangeAvailable = range.from <= range.to;
  const awaitingClose = currentMonthAwaitingClose(session, visibleMonth, origin.data?.timezone, origin.data?.startedAt);

  const driverContent = origin.isLoading ? (
    <LoadingState label={t("insights.loading")} />
  ) : origin.isError ? (
    <ErrorState title={t("insights.error")} description={t("ui.state.errorDescription")} onRetry={() => origin.refetch()} retryLabel={t("common.retryAction")} />
  ) : !origin.data ? (
    <EmptyState title={t("insights.noOrigin")} description={t("insights.noOriginHint")} />
  ) : !scopeReady ? (
    <EmptyState title={t("insights.scopeRequired")} description={t("insights.scopeRequiredHint")} />
  ) : !rangeAvailable ? (
    <EmptyState title={t(awaitingClose ? "insights.currentMonthUnclosed" : "insights.noAssetChangeData")} description={t(awaitingClose ? "insights.currentMonthUnclosedHint" : "insights.noAssetChangeDataHint")} />
  ) : (
    <ChangeDriversTab request={request} session={session} scope={scope} onOpenHistory={onOpenHistory} onOpenReturnAnalysis={onOpenReturnAnalysis} />
  );

  return (
    <div className="flex flex-col gap-4">
      <PageChrome pageId="asset-changes" title={t("insights.assetChanges")} />
      <Tabs className="flex flex-col gap-4" value={session.assetTab} onValueChange={(value) => setAssetView({ tab: value as typeof session.assetTab })}>
        <TabsList data-assistant-effect="presentation" className="self-start">
          <TabsTrigger value="trend">{t("insights.assetTrend")}</TabsTrigger>
          <TabsTrigger value="drivers">{t("insights.drivers")}</TabsTrigger>
          <TabsTrigger value="categories">{t("insights.categories")}</TabsTrigger>
        </TabsList>
        <AnalysisFilterBar session={session} resolvedRange={rangeAvailable ? range : undefined} onChange={setFilters} onReset={reset} onClearAdditionalFilters={clearAdditionalFilters} />
        <TabsContent value="drivers">{driverContent}</TabsContent>
        <TabsContent value="trend"><AssetTrendTab session={session} /></TabsContent>
        <TabsContent value="categories"><CategoriesTab session={session} onOpenHistory={onOpenHistory} /></TabsContent>
      </Tabs>
    </div>
  );
}
