import { NavigationContext } from "@/app/NavigationContext";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test/queryClient";
import { useAnalysisStore } from "@/stores/analysis";
import type { AnalysisNavigationContext } from "@/app/navigation";
import { AssetChangesPage } from "./AssetChangesPage";

const assetChange = vi.fn();
const assetDriverDetail = vi.fn();
const categories = vi.fn();
const categoryDetail = vi.fn();
const historyOrigin = vi.fn();

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/analysis", () => ({
  Service: {
    AssetChange: (...args: unknown[]) => assetChange(...args),
    AssetDriverDetail: (...args: unknown[]) => assetDriverDetail(...args),
    AssetTrend: vi.fn(),
    Categories: (...args: unknown[]) => categories(...args),
    CategoryDetail: (...args: unknown[]) => categoryDetail(...args),
    ReturnCalendar: vi.fn(),
    ReturnDay: vi.fn(),
    ReturnTrend: vi.fn(),
    Contribution: vi.fn(),
    ContributionItem: vi.fn(),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/history", () => ({
  Service: { HistoryOrigin: (...args: unknown[]) => historyOrigin(...args) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/household", () => ({
  Service: { Bootstrap: () => Promise.resolve({ household: { id: "h1", baseCurrency: "USD" } }) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/settings", () => ({
  Service: { Load: () => Promise.resolve({ currency: "USD", weekStart: "monday", dateFormat: "year-first", timezone: "UTC" }) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/account", () => ({
  Service: { ListAccounts: () => Promise.resolve([{ account: { id: "account-1", name: "Brokerage" } }]) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/instrument", () => ({
  Service: { ListInstruments: () => Promise.resolve([{ id: "instrument-1", name: "QQQ", archivedAt: null }]) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/catalog", () => ({
  Service: { Catalog: () => Promise.resolve({}) },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/directory", () => ({
  Service: { ListMembers: () => Promise.resolve([]) },
}));

function renderPage(props: { onOpenHistory?: (filters: { from?: string; to?: string; accountId?: string; instrumentId?: string }, activityId?: string) => void; onOpenReturnAnalysis?: (analysis: AnalysisNavigationContext) => void } = {}) {
  const queryClient = createTestQueryClient();
  const view = render(<QueryClientProvider client={queryClient}><AssetChangesPage {...props} /></QueryClientProvider>);
  return { queryClient, ...view };
}

describe("AssetChangesPage", () => {
  beforeEach(() => {
    useAnalysisStore.getState().reset();
    useAnalysisStore.getState().setAssetView({ tab: "drivers" });
    useAnalysisStore.getState().setFilters({ from: "2026-09-01", to: "2026-09-06" });
    historyOrigin.mockReset();
    assetChange.mockReset();
    assetDriverDetail.mockReset();
    categories.mockReset();
    categoryDetail.mockReset();
    historyOrigin.mockResolvedValue({ id: "origin-1", timezone: "UTC" });
    assetChange.mockResolvedValue({
      summary: {
        beginningValue: { amount: "100", currency: "USD" },
        endingValue: { amount: "125", currency: "USD" },
        change: { amount: "25", currency: "USD" },
      },
      waterfall: [
        { key: "income", label: "Income", bucket: "income", amount: { amount: "10", currency: "USD" } },
        { key: "price_change", label: "Price change", bucket: "price_change", amount: { amount: "20", currency: "USD" } },
        { key: "residual", label: "Unexplained difference", bucket: "residual", amount: { amount: "-5", currency: "USD" } },
      ],
      groups: [
        { key: "cash", label: "Cash flows", amount: { amount: "10", currency: "USD" }, rows: [{ key: "income", label: "Income", bucket: "income", amount: { amount: "10", currency: "USD" } }] },
        { key: "market", label: "Market & investment", amount: { amount: "20", currency: "USD" }, rows: [
          { key: "price_change", label: "Price change", bucket: "price_change", amount: { amount: "20", currency: "USD" } },
          { key: "dividend_interest", label: "Dividend & interest", bucket: "dividend_interest", amount: { amount: "20", currency: "USD" } },
        ] },
        { key: "other", label: "Other", amount: { amount: "-5", currency: "USD" }, rows: [{ key: "residual", label: "Unexplained difference", bucket: "residual", amount: { amount: "-5", currency: "USD" } }] },
      ],
      available: true,
      status: "partial",
      missingReason: "one component is incomplete",
      valuationForced: null,
      residualIssueCount: 1,
    });
    assetDriverDetail.mockResolvedValue({
      driverKey: "residual",
      byInstrument: [],
      byAccount: [],
      residualDetails: [{ date: "2026-09-02", componentKey: "account-1/holding:h1/instrument:instrument-1", accountId: "account-1", holdingId: "h1", instrumentId: "instrument-1", amount: { amount: "-5", currency: "USD" } }],
      available: true,
      status: "partial",
      missingReason: "one component is incomplete",
      valuationForced: null,
    });
  });

  afterEach(() => { cleanup(); vi.useRealTimers(); });

  it.each([
    ["fx_conversion_spread", "FX conversion spread", /actual conversion amounts/],
    ["fx_impact", "Holding-period FX change", /while holding foreign-currency cash/],
  ])("explains %s separately with cash and account attribution", async (bucket, label, explanation) => {
    const user = userEvent.setup();
    const rows = [
      { key: "fx_conversion_spread", bucket: "fx_conversion_spread", label: "spread", amount: { amount: "-74.084", currency: "CNY" } },
      { key: "fx_impact", bucket: "fx_impact", label: "FX", amount: { amount: "148.148", currency: "CNY" } },
    ];
    assetChange.mockResolvedValue({ summary: { beginningValue: { amount: "10000", currency: "CNY" }, endingValue: { amount: "10074.064", currency: "CNY" }, change: { amount: "74.064", currency: "CNY" } }, waterfall: rows, groups: [{ key: "market", label: "Market", rows, amount: { amount: "74.064", currency: "CNY" } }], available: true, status: "ok" });
    assetDriverDetail.mockResolvedValue({ driverKey: bucket, byInstrument: [{ key: "cash:USD", label: "cash:USD", amount: rows[0].amount }, { key: "cash:SGD", label: "cash:SGD", amount: { amount: "1", currency: "USD" } }], byAccount: [{ key: "account-1", accountId: "account-1", label: "account-1", amount: rows[0].amount }], available: true, status: "ok" });
    renderPage({ onOpenReturnAnalysis: vi.fn() });
    const region = await screen.findByRole("region", { name: "Change attribution" });
    expect(within(region).getByRole("button", { name: /FX conversion spread/ })).toBeInTheDocument();
    expect(within(region).getByRole("button", { name: /Holding-period FX change/ })).toBeInTheDocument();
    await user.click(within(region).getByRole("button", { name: new RegExp(label) }));
    const sheet = await screen.findByRole("dialog");
    expect(await within(sheet).findByText(explanation)).toBeInTheDocument();
    expect(within(sheet).getByText("Cash · USD")).toBeInTheDocument();
    expect(within(sheet).getByText("Cash · SGD")).toBeInTheDocument();
    expect(await within(sheet).findByText("Brokerage")).toBeInTheDocument();
    expect(within(sheet).getByRole("button", { name: "Open return analysis" })).toBeInTheDocument();
    expect(assetDriverDetail).toHaveBeenCalledWith(expect.anything(), bucket);
  });

  it("explains the unclosed default month without requesting change drivers", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-10-01T12:00:00Z"));
    useAnalysisStore.getState().setFilters({ from: "", to: "" });
    historyOrigin.mockResolvedValue({ id: "origin-1", timezone: "UTC", startedAt: "2026-01-01T00:00:00Z" });
    renderPage();
    expect(await screen.findByText("No closed dates in the current month yet.")).toBeInTheDocument();
    expect(assetChange).not.toHaveBeenCalled();
    expect(screen.getByLabelText("From")).not.toHaveTextContent("2026-10-01");
    expect(screen.getByLabelText("To")).not.toHaveTextContent("2026-09-30");
  });

  it("renders a reconciling summary, waterfall, grouped drivers, and residual detail", async () => {
    const user = userEvent.setup();
    renderPage();
    expect(await screen.findByText("Net Worth Change")).toBeInTheDocument();
    expect(screen.getByText("+US$25.00")).toBeInTheDocument();
    expect(screen.getByTestId("asset-waterfall")).toBeInTheDocument();
    expect(screen.getByText("Change attribution")).toBeInTheDocument();
    expect(screen.getByText("Cash flows")).toBeInTheDocument();
    expect(screen.getByText("Market & Investment")).toBeInTheDocument();
    expect(screen.getByText("Other")).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Change attribution" })).getByRole("button", { name: /Income/ })).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Change attribution" })).getByRole("button", { name: /Price Change/ })).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Change attribution" })).getByRole("button", { name: /Dividend & Interest/ })).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Change attribution" })).getByRole("button", { name: /Unexplained difference/ })).toHaveClass("border-warning/40");
    expect(assetChange).toHaveBeenCalledWith(expect.objectContaining({ from: "2026-09-01", to: "2026-09-06" }));
    await screen.findByRole("option", { name: "Brokerage" });

    await user.click(within(screen.getByRole("region", { name: "Change attribution" })).getByRole("button", { name: /Unexplained difference/ }));
    expect(await screen.findByText("Component / day")).toBeInTheDocument();
    expect(screen.queryByText("account-1/holding:h1/instrument:instrument-1")).not.toBeInTheDocument();
    expect(screen.getByText("2026-09-02")).toBeInTheDocument();
    expect(await screen.findByText("Brokerage · QQQ")).toBeInTheDocument();
    expect(assetDriverDetail).toHaveBeenCalledWith(expect.objectContaining({ from: "2026-09-01", to: "2026-09-06" }), "residual");
  });

  it("opens the matching ledger activity day and dimensions from residual detail", async () => {
    const user = userEvent.setup();
    const onOpenHistory = vi.fn();
    renderPage({ onOpenHistory });
    const trigger = await within(await screen.findByRole("region", { name: "Change attribution" })).findByRole("button", { name: /Unexplained difference/ });
    await user.click(trigger);
    await user.click(await screen.findByRole("button", { name: "View in ledger activity" }));
    expect(onOpenHistory).toHaveBeenCalledWith({ from: "2026-09-02", to: "2026-09-02", accountId: "account-1", instrumentId: "instrument-1" }, undefined, trigger);
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(screen.queryByRole("button", { name: "Open return analysis" })).not.toBeInTheDocument();
  });

  it("passes a category record ID separately from its ledger activity list filters", async () => {
    useAnalysisStore.getState().setAssetView({ tab: "categories" });
    categories.mockResolvedValue({ available: true, status: "ok", rows: [{ key: "groceries", label: "Groceries", amount: { amount: "-25", currency: "USD" } }] });
    categoryDetail.mockResolvedValue({ available: true, status: "ok", activityRefs: [{ activityId: "activity-exact", date: "2026-09-02", accountId: "account-1", instrumentId: "instrument-1", amount: { amount: "-25", currency: "USD" } }] });
    const onOpenHistory = vi.fn();
    const user = userEvent.setup();
    renderPage({ onOpenHistory });
    const trigger = await screen.findByRole("button", { name: /Groceries/ });
    await user.click(trigger);
    const dialog = await screen.findByRole("dialog");
    await user.click(await within(dialog).findByRole("button", { name: "View in ledger activity" }));
    expect(onOpenHistory).toHaveBeenCalledWith({ from: "2026-09-02", to: "2026-09-02", accountId: "account-1", instrumentId: "instrument-1" }, "activity-exact", trigger);
  });

  it("opens Contribution from a Price Change driver with the shared analysis window", async () => {
    const user = userEvent.setup();
    const onOpenReturnAnalysis = vi.fn();
    assetDriverDetail.mockResolvedValue({
      driverKey: "price_change",
      byInstrument: [{ key: "instrument-1", instrumentId: "instrument-1", label: "QQQ", amount: { amount: "20", currency: "USD" } }],
      byAccount: [{ key: "account-1", accountId: "account-1", label: "Brokerage", amount: { amount: "20", currency: "USD" } }],
      residualDetails: [],
      available: true,
      status: "ok",
      missingReason: null,
      valuationForced: null,
    });
    renderPage({ onOpenReturnAnalysis });
    const trigger = await within(await screen.findByRole("region", { name: "Change attribution" })).findByRole("button", { name: /Price Change/ });
    await user.click(trigger);
    await user.click(await screen.findByRole("button", { name: "Open return analysis" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(onOpenReturnAnalysis).toHaveBeenCalledWith(expect.objectContaining({
      scope: "portfolio",
      includeCash: true,
      from: "2026-09-01",
      to: "2026-09-06",
      returnType: "total_return",
    }), trigger);
  });

  it("does not offer Contribution from cash-flow drivers", async () => {
    const user = userEvent.setup();
    const onOpenReturnAnalysis = vi.fn();
    assetDriverDetail.mockResolvedValue({
      driverKey: "income",
      byInstrument: [],
      byAccount: [{ key: "account-1", accountId: "account-1", label: "Brokerage", amount: { amount: "10", currency: "USD" } }],
      residualDetails: [],
      available: true,
      status: "ok",
      missingReason: null,
      valuationForced: null,
    });
    renderPage({ onOpenReturnAnalysis });
    await user.click(await within(await screen.findByRole("region", { name: "Change attribution" })).findByRole("button", { name: /Income/ }));
    await waitFor(() => expect(assetDriverDetail).toHaveBeenCalledWith(expect.anything(), "income"));
    expect(screen.queryByRole("button", { name: "Open return analysis" })).not.toBeInTheDocument();
    expect(onOpenReturnAnalysis).not.toHaveBeenCalled();
  });

  it("does not render a zero-value driver row and preserves the partial marker", async () => {
    renderPage();
    expect(await screen.findByText("Partial coverage")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Zero/ })).not.toBeInTheDocument();
    expect(within(screen.getByTestId("change-drivers")).getByText("one component is incomplete")).toBeInTheDocument();
  });

  it("shows the product empty state when no asset days are available", async () => {
    assetChange.mockResolvedValueOnce({ available: false, status: "unavailable", missingReason: "no usable asset days are available for this period", waterfall: [], groups: [], summary: {}, valuationForced: null });
    renderPage();
    expect(await screen.findByText("No asset change data for this period.")).toBeInTheDocument();
    expect(screen.getByText("No usable asset days are available for this period.")).toBeInTheDocument();
  });

  it("keeps a residual issue entry when net residual is zero", async () => {
    const user = userEvent.setup();
    assetChange.mockResolvedValue({
      summary: { beginningValue: { amount: "100", currency: "USD" }, endingValue: { amount: "100", currency: "USD" }, change: { amount: "0", currency: "USD" } },
      waterfall: [],
      groups: [],
      available: true,
      status: "partial",
      missingReason: "one component is incomplete",
      valuationForced: null,
      residualIssueCount: 2,
    });
    renderPage();
    expect(await screen.findByRole("button", { name: /Unexplained differences \(2\)/ })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Unexplained differences \(2\)/ }));
    expect(await screen.findByText("Component / day")).toBeInTheDocument();
    expect(assetDriverDetail).toHaveBeenCalledWith(expect.anything(), "residual");
  });

  it("refreshes the driver sheet total from the current response", async () => {
    const user = userEvent.setup();
    const { queryClient } = renderPage();
    await user.click(await within(await screen.findByRole("region", { name: "Change attribution" })).findByRole("button", { name: /Unexplained difference/ }));
    const sheet = await screen.findByRole("dialog");
    expect(sheet.querySelector(".text-2xl")).toHaveTextContent("-US$5.00");
    assetChange.mockResolvedValue({
      summary: { beginningValue: { amount: "100", currency: "USD" }, endingValue: { amount: "115", currency: "USD" }, change: { amount: "15", currency: "USD" } },
      waterfall: [
        { key: "income", label: "Income", bucket: "income", amount: { amount: "10", currency: "USD" } },
        { key: "price_change", label: "Price change", bucket: "price_change", amount: { amount: "20", currency: "USD" } },
        { key: "residual", label: "Unexplained difference", bucket: "residual", amount: { amount: "-10", currency: "USD" } },
      ],
      groups: [
        { key: "other", label: "Other", amount: { amount: "-10", currency: "USD" }, rows: [{ key: "residual", label: "Unexplained difference", bucket: "residual", amount: { amount: "-10", currency: "USD" } }] },
      ],
      available: true,
      status: "partial",
      missingReason: "one component is incomplete",
      valuationForced: null,
      residualIssueCount: 1,
    });
    assetDriverDetail.mockResolvedValue({
      driverKey: "residual",
      byInstrument: [],
      byAccount: [],
      residualDetails: [{ date: "2026-09-02", componentKey: "account-1/holding:h1/instrument:instrument-1", accountId: "account-1", holdingId: "h1", instrumentId: "instrument-1", amount: { amount: "-10", currency: "USD" } }],
      available: true,
      status: "partial",
      missingReason: "one component is incomplete",
      valuationForced: null,
    });
    await queryClient.invalidateQueries({ queryKey: ["analysis"] });
    await waitFor(() => expect(screen.getByRole("dialog").querySelector(".text-2xl")).toHaveTextContent("-US$10.00"));
  });
  it("opens period-specific Data Health from a partial result", async () => {
    useAnalysisStore.getState().setFilters({ from: "2026-09-01", to: "2026-09-06" });
    const open = vi.fn();
    assetChange.mockResolvedValue({ available: true, status: "partial", summary: {}, waterfall: [], groups: [] });
    const client = createTestQueryClient();
    render(<QueryClientProvider client={client}><NavigationContext.Provider value={{ open, openHealth: vi.fn() }}><AssetChangesPage /></NavigationContext.Provider></QueryClientProvider>);
    await userEvent.click(await screen.findByRole("button", { name: "View gaps for this period" }));
    expect(open).toHaveBeenCalledWith({ page: "data-health", focus: { rangeStart: "2026-09-01", rangeEnd: "2026-09-06" } });
  });

});
