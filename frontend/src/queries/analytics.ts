import { callCancellableService } from "@/lib/wailsCancellation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Service as AnalyticsService } from "../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/analytics";
import { Service as PortfolioService } from "../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/portfolio";
import { callService } from "@/lib/wails";
import { queryKeys } from "@/queries/keys";

export type AnalyticsTrendRange = "30d" | "ytd" | "1y" | "all" | `${string}:${string}`;
export type AnalyticsRange =
  | { kind: "trend"; value: AnalyticsTrendRange }
  | { kind: "custom"; from: string; to: string };

export function useNetWorthTrend(range: AnalyticsRange, active = true) {
  const queryClient = useQueryClient();
  return useQuery({
    queryKey: queryKeys.analytics.netWorthTrend(range),
    queryFn: async () => {
      if (range.kind !== "trend") {
        throw new Error("Net worth trend does not support custom date ranges");
      }
      const trend = await callService(() => PortfolioService.NetWorthTrend(range.value));
      // The trend read can materialize closed-day snapshots. A concurrent
      // health scan may have read the older coverage even on first load.
      const health = { queryKey: queryKeys.marketdata.health, exact: true };
      await queryClient.cancelQueries(health);
      void queryClient.invalidateQueries(health);
      return trend;
    },
    enabled: active && range.kind === "trend",
  });
}

export function useInstrumentHoldings(enabled = true, accountId = "") {
  return useQuery({
    queryKey: accountId ? [...queryKeys.analytics.instrumentHoldings, accountId] : queryKeys.analytics.instrumentHoldings,
    enabled, staleTime: 60_000,
    queryFn: ({ signal }) => callCancellableService(signal, () => accountId ? AnalyticsService.AccountHoldingDetails(accountId) : AnalyticsService.InstrumentHoldings()),
  });
}

/** Instrument-type holding groups for the household, or for one account when accountId is set. */
export function useInstrumentHoldingGroups(enabled = true, accountId = "") {
  return useQuery({
    queryKey: [...queryKeys.analytics.instrumentHoldings, "groups", accountId],
    enabled, staleTime: 60_000,
    queryFn: ({ signal }) => callCancellableService(signal, () => accountId ? AnalyticsService.AccountHoldingGroups(accountId) : AnalyticsService.InstrumentHoldingGroups()),
  });
}
