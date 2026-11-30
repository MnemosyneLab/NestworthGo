import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { createTestQueryClient } from "@/test/queryClient";
import { queryKeys } from "@/queries/keys";
import { useNetWorthTrend } from "./analytics";
import { useMarketDataHealth } from "./marketdata";
import { usePortfolioTrend } from "./portfolio";

const trendCalls = vi.hoisted(() => ({ netWorth: vi.fn(async () => ({ points: [] })), portfolio: vi.fn(async () => ({ points: [] })) }));
const scanHealth = vi.hoisted(() => vi.fn(async () => ({ healthy: false, issueCount: 23, issues: [] })));
// analytics imports the native runtime transitively through bindings and the
// cancellation helper. Keep its browser drag polling out of this hook test.
vi.mock("@wailsio/runtime", () => ({
  Call: { ByID: vi.fn(() => { throw new Error("Unexpected native call in hidden trend test"); }) },
}));
vi.mock("../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/portfolio", () => ({
  Service: { NetWorthTrend: trendCalls.netWorth, PortfolioTrend: trendCalls.portfolio },
}));
vi.mock("../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/marketdata", () => ({
  Service: { ScanMarketDataHealth: scanHealth },
}));

describe("hidden trend reads", () => {
  it("retains mounted query state and fetches invalidated data on reactivation", async () => {
    trendCalls.netWorth.mockClear();
    trendCalls.portfolio.mockClear();
    const client = createTestQueryClient({ retry: false });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    const view = renderHook(({ active }) => ({
      netWorth: useNetWorthTrend({ kind: "trend", value: "30d" }, active),
      portfolio: usePortfolioTrend("30d", active),
    }), { wrapper, initialProps: { active: true } });
    await waitFor(() => expect(trendCalls.netWorth).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(trendCalls.portfolio).toHaveBeenCalledTimes(1));
    view.rerender({ active: false });
    await client.invalidateQueries({ queryKey: queryKeys.analytics.netWorthTrend({ kind: "trend", value: "30d" }) });
    await client.invalidateQueries({ queryKey: queryKeys.portfolio.trend("30d") });
    expect(trendCalls.netWorth).toHaveBeenCalledTimes(1);
    expect(trendCalls.portfolio).toHaveBeenCalledTimes(1);
    view.rerender({ active: true });
    await waitFor(() => expect(trendCalls.netWorth).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(trendCalls.portfolio).toHaveBeenCalledTimes(2));
    expect(view.result.current.netWorth.data).toBeDefined();
    expect(view.result.current.portfolio.data).toBeDefined();
  });
});

it.each(["finished", "pending"])("rescans Data Health after the Overview trend when its initial health read is %s", async (initialRead) => {
  trendCalls.netWorth.mockClear();
  scanHealth.mockReset();
  scanHealth.mockResolvedValue({ healthy: false, issueCount: 23, issues: [] });
  const earlier = { healthy: false, issueCount: 21, issues: [] };
  let completeEarlierScan = () => {};
  if (initialRead === "finished") {
    scanHealth.mockResolvedValueOnce(earlier);
  } else {
    scanHealth.mockImplementationOnce(() => new Promise(resolve => { completeEarlierScan = () => resolve(earlier); }));
  }
  let completeTrend = () => {};
  trendCalls.netWorth.mockImplementationOnce(() => new Promise(resolve => { completeTrend = () => resolve({ points: [] }); }));

  const client = createTestQueryClient({ retry: false });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  const view = renderHook(() => ({
    health: useMarketDataHealth(),
    netWorth: useNetWorthTrend({ kind: "trend", value: "30d" }),
  }), { wrapper });
  await waitFor(() => expect(scanHealth).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(view.result.current.health.data?.issueCount).toBe(initialRead === "finished" ? 21 : undefined));

  await act(async () => completeTrend());
  await waitFor(() => expect(view.result.current.health.data?.issueCount).toBe(23));
  await act(async () => completeEarlierScan());
  expect(view.result.current.health.data?.issueCount).toBe(23);
  expect(scanHealth).toHaveBeenCalledTimes(2);
  expect(trendCalls.netWorth).toHaveBeenCalledTimes(1);
});
