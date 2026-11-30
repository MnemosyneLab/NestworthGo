import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AnalysisNavigationContext } from "@/app/navigation";
import { PageChrome } from "@/components/layout/PageChrome";
import { effectiveRange, periodRange } from "./analysisRequest";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AnalysisFilterBar } from "@/features/insights/AnalysisFilterBar";
import { ReturnCalendarTab } from "@/features/insights/ReturnCalendarTab";
import { ReturnTrendTab } from "@/features/insights/ReturnTrendTab";
import { ContributionTab } from "@/features/insights/ContributionTab";
import { currentMonth } from "@/features/insights/calendar";
import { useAnalysisStore } from "@/stores/analysis";
import { useHistoryOrigin } from "@/queries/history";
import type { HistoryNavigationFilters } from "@/app/navigation";

export function ReturnAnalysisPage({ onOpenAssetChanges, onOpenHistory }: { onOpenAssetChanges?: (analysis: AnalysisNavigationContext, returnFocus?: HTMLElement) => void; onOpenHistory?: (filters: HistoryNavigationFilters, returnFocus?: HTMLElement) => void }) {
  const { t } = useTranslation();
  const session = useAnalysisStore();
  const setFilters = useAnalysisStore((state) => state.setFilters);
  const setReturnView = useAnalysisStore((state) => state.setReturnView);
  const reset = useAnalysisStore((state) => state.resetFilters);
  const clearAdditionalFilters = useAnalysisStore((state) => state.clearAdditionalFilters);
  const origin = useHistoryOrigin();
  const [calendarView, setCalendarView] = useState<"month" | "year">("month");
  const visibleMonth = session.returnCursor || currentMonth(origin.data?.timezone);
  const year = visibleMonth.slice(0, 4);
  const resolvedRange = session.returnTab === "calendar" && calendarView === "year" && !session.from && !session.to
    ? periodRange(session, `${year}-01-01`, `${year}-12-31`, origin.data?.timezone, origin.data?.startedAt)
    : effectiveRange(session, session.returnTab === "calendar" ? visibleMonth : currentMonth(origin.data?.timezone), origin.data?.timezone, origin.data?.startedAt);

  const changeTab = (tab: typeof session.returnTab) => {
    // Freeze the period shown by the calendar before the other projections
    // resolve their default month. An explicit selection remains authoritative.
    if (session.returnTab === "calendar" && tab !== "calendar" && origin.data?.timezone && resolvedRange.from <= resolvedRange.to) {
      setFilters(resolvedRange);
    }
    setReturnView({ tab });
  };

  useEffect(() => {
    if (!session.returnCursor && !origin.isLoading) setReturnView({ cursor: currentMonth(origin.data?.timezone) });
  }, [origin.data?.timezone, origin.isLoading, session.returnCursor, setReturnView]);

  return (
    <div className="flex flex-col gap-4" data-assistant-page="return-analysis">
      <PageChrome pageId="return-analysis" title={t("insights.returnAnalysis")} />
      <Tabs className="flex flex-col gap-4" value={session.returnTab} onValueChange={(value) => changeTab(value as typeof session.returnTab)}>
        <TabsList data-assistant-effect="presentation" className="self-start" data-assistant-module="views">
          <TabsTrigger value="calendar">{t("insights.calendar")}</TabsTrigger>
          <TabsTrigger value="trend">{t("insights.trend")}</TabsTrigger>
          <TabsTrigger value="contribution">{t("insights.contribution")}</TabsTrigger>
        </TabsList>
        <AnalysisFilterBar compact={session.returnTab === "contribution"} session={session} resolvedRange={resolvedRange} onChange={(filters) => { setFilters(filters); if (filters.to) setReturnView({ cursor: filters.to.slice(0, 7) }); }} onReset={reset} onClearAdditionalFilters={clearAdditionalFilters} />
        <TabsContent value="calendar" data-assistant-module="calendar">
          <ReturnCalendarTab session={session} view={calendarView} onViewChange={setCalendarView} onCursorChange={(cursor) => setReturnView({ cursor })} onOpenAssetChanges={onOpenAssetChanges} />
        </TabsContent>
        <TabsContent value="trend" data-assistant-module="trend"><ReturnTrendTab session={session} /></TabsContent>
        <TabsContent value="contribution" data-assistant-module="contribution"><ContributionTab session={session} onOpenHistory={onOpenHistory} /></TabsContent>
      </Tabs>
    </div>
  );
}
