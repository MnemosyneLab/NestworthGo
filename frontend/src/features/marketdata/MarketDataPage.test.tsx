import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test/queryClient";
import type { HealthFocus } from "@/app/navigation";
import { MarketDataPage } from "./MarketDataPage";
import { formatTimestamp } from "@/lib/time";

const refreshAll = vi.fn();
const refreshMissing = vi.fn(async () => ({ items: [] as Array<{ targetKey: string; kind: string; status: string }>, rateLimited: false }));
const listInstruments = vi.fn();
const currentInstrumentQuote = vi.fn();
const currentFXQuote = vi.fn();
const listFXPreferences = vi.fn();
const setFXPreference = vi.fn();
const instrumentQuoteSeries = vi.fn();
const fxQuoteSeries = vi.fn();
const overview = vi.fn();
const appendManualFXQuote = vi.fn();
const createInstrument = vi.fn();
const getCurrentSyncJob = vi.fn(async () => ({ jobId: "" }));
const previewSync = vi.fn();
const startSync = vi.fn();
const cancelSyncJob = vi.fn();
const cancelRefresh = vi.fn(async () => undefined);
const refreshListeners = new Map<string, (event: { data: unknown }) => void>();
const startRefresh = (operation: () => Promise<unknown>) => async (requestId: string) => {
  const result = await operation();
  queueMicrotask(() => refreshListeners.get("marketdata.refresh.completed")?.({ data: { requestId, status: "completed", result } }));
};

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (name: string, listener: (event: { data: unknown }) => void) => {
      refreshListeners.set(name, listener);
      return () => refreshListeners.delete(name);
    },
  },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/marketdata", () => ({
  Service: {
    StartRefreshAll: (requestId: string) => startRefresh(refreshAll)(requestId),
    StartRefreshMissingOrStale: (requestId: string) => startRefresh(refreshMissing)(requestId),
    CancelRefresh: () => cancelRefresh(),
    GetCurrentSyncJob: () => getCurrentSyncJob(),
    ReviewMarketDataSync: (request: unknown) => previewSync(request),
    ConfirmMarketDataSync: (request: unknown, reviewId: string) => startSync(request, reviewId),
    StartMarketDataSync: (request: unknown) => startSync(request),
    CancelSyncJob: (jobId: string) => cancelSyncJob(jobId),
    ScanMarketDataHealth: () => Promise.resolve({ healthy: true, issueCount: 0, executableCount: 0, prerequisiteCount: 0, snapshotDays: 0, issues: [] }),
    SearchInstruments: vi.fn().mockResolvedValue([]),
  },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/instrument", () => ({
  Service: {
    ListInstruments: () => listInstruments(),
    CreateInstrument: (...args: unknown[]) => createInstrument(...args),
    UpdateInstrument: vi.fn(),
    ArchiveInstrument: vi.fn(),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/liquidity", () => ({
  Service: { ListProducts: () => Promise.resolve([]), Overview: vi.fn() },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/quote", () => ({
  Service: {
    CurrentInstrumentQuote: (id: string) => currentInstrumentQuote(id),
    CurrentFXQuote: (a: string, b: string) => currentFXQuote(a, b),
    ListFXPreferences: () => listFXPreferences(),
    SetFXPreference: (a: string, b: string, source: string) => setFXPreference(a, b, source),
    AppendManualFXQuote: (...args: unknown[]) => appendManualFXQuote(...args),
    InstrumentQuoteSeries: (...args: unknown[]) => instrumentQuoteSeries(...args),
    FXQuoteSeries: (...args: unknown[]) => fxQuoteSeries(...args),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/catalog", async () => {
  const { TEST_CATALOG } = await import("@/test/catalog");
  return { Service: { Catalog: () => Promise.resolve(TEST_CATALOG) } };
});

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/household", () => ({
  Service: {
    Bootstrap: () =>
      Promise.resolve({
        household: { id: "h1", name: "Test", baseCurrency: "USD", createdAt: "", updatedAt: "" },
        members: [],
        institutions: [],
        groups: [],
      }),
  },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/portfolio", () => ({
  Service: { Overview: () => overview() },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/settings", () => ({
  Service: {
    Load: () => Promise.resolve({ timezone: "Pacific/Auckland", fxProvider: "frankfurter" }),
    SupportedCurrencies: () => Promise.resolve(["USD", "CNY", "SGD"]),
    FXProviders: () => Promise.resolve(["frankfurter"]),
  },
}));

function renderPage(focus?: HealthFocus) {
  const queryClient = createTestQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <MarketDataPage focus={focus} />
    </QueryClientProvider>,
  );
}

describe("MarketDataPage", () => {
  beforeEach(() => {
    refreshAll.mockReset();
    refreshMissing.mockClear();
    listInstruments.mockReset();
    currentInstrumentQuote.mockReset();
    currentFXQuote.mockReset();
    listFXPreferences.mockReset();
    setFXPreference.mockReset();
    appendManualFXQuote.mockReset();
    createInstrument.mockReset();
    getCurrentSyncJob.mockReset();
    previewSync.mockReset();
    startSync.mockReset();
    cancelSyncJob.mockReset();
    cancelRefresh.mockReset();
    overview.mockReset();
    instrumentQuoteSeries.mockReset();
    fxQuoteSeries.mockReset();
    getCurrentSyncJob.mockResolvedValue({ jobId: "" });
    previewSync.mockResolvedValue({
      reviewId: "review-1",
      estimatedRequestCount: 3,
      instrumentTargets: 1,
      fxTargets: 1,
      latestInstrumentCount: 1,
      latestFxCount: 1,
      snapshotWorkEstimate: 2,
      unresolved: [],
      items: [{ targetKey: "instrument:i1", label: "Invesco NASDAQ 100 ETF", symbol: "QQQM", kind: "history_instrument", status: "planned", provider: "yahoo_finance", startDate: "2026-09-07", endDate: "2026-09-17", detail: "missing_or_recheck" }],
    });
    startSync.mockImplementation(async () => {
      const job = {
        jobId: "job-1",
        outcome: "running",
        phase: "historical_instruments",
        completedTargets: 1,
        targetCount: 2,
        estimatedRequests: 3,
        current: { targetKey: "instrument:i1", label: "Invesco NASDAQ 100 ETF", symbol: "QQQM", kind: "history_instrument", status: "running", provider: "yahoo_finance", startDate: "2026-09-07", endDate: "2026-09-17" },
        scope: { scope: "repair_all" },
      };
      getCurrentSyncJob.mockResolvedValue(job);
      return { job, attached: false, conflict: false };
    });
    cancelSyncJob.mockImplementation(async () => {
      const job = { jobId: "job-1", outcome: "cancelled", phase: "cancelled" };
      getCurrentSyncJob.mockResolvedValue(job);
      return job;
    });
    instrumentQuoteSeries.mockResolvedValue({ range: "30d", points: [], observations: [], outsideRange: false });
    fxQuoteSeries.mockResolvedValue({ range: "30d", points: [], observations: [], outsideRange: false });
    listInstruments.mockResolvedValue([]);
    currentInstrumentQuote.mockResolvedValue(null);
    currentFXQuote.mockResolvedValue(null);
    listFXPreferences.mockResolvedValue([]);
    overview.mockResolvedValue({ missingInputs: [] });
  });

  it("shows saved instrument prices and FX rates before a refresh", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider" }]);
    currentInstrumentQuote.mockResolvedValue({
      id: "q1",
      instrumentId: "i1",
      unitPrice: "12.5",
      currency: "USD",
      sourceKind: "provider",
      sourceKey: "yahoo_finance",
      quotedAt: "2024-01-01T00:00:00Z",
      createdAt: "2024-01-01T00:00:00Z",
      delayed: true,
    });
    listFXPreferences.mockResolvedValue([
      {
        householdId: "h1",
        currencyA: "CNY",
        currencyB: "SGD",
        sourceKind: "provider",
        createdAt: "2024-01-01T00:00:00Z",
        updatedAt: "2024-01-01T00:00:00Z",
      },
    ]);
    currentFXQuote.mockResolvedValue({
      id: "fx1",
      householdId: "h1",
      baseCurrency: "CNY",
      quoteCurrency: "SGD",
      rate: "0.19",
      sourceKind: "provider",
      sourceKey: "frankfurter",
      quotedAt: "2024-01-01T00:00:00Z",
      createdAt: "2024-01-01T00:00:00Z",
      delayed: false,
    });

    renderPage();

    await screen.findByText("Global Equity Fund");
    await screen.findByText("Latest: US$12.50");
    expect(screen.getByText("Delayed")).toBeInTheDocument();
    expect(screen.getByText(/yahoo_finance/)).toBeInTheDocument();
    const savedInstrument = screen.getByTestId("saved-instrument-i1");
    expect(savedInstrument).toHaveClass("grid-cols-[minmax(0,1fr)_auto]");
    expect(within(savedInstrument).queryByRole("combobox")).not.toBeInTheDocument();
    expect(within(savedInstrument).getAllByRole("button")).toHaveLength(1);
    expect(within(savedInstrument).getByRole("button", { name: /^Edit / }).parentElement).toHaveClass("row-start-1");
    expect(savedInstrument).toHaveTextContent("Global Equity Fund");
    expect(savedInstrument).toHaveTextContent("Latest: US$12.50");
    expect(savedInstrument).toHaveTextContent(formatTimestamp("2024-01-01T00:00:00Z", "Pacific/Auckland", "en"));

    await userEvent.click(screen.getByRole("tab", { name: "FX rates" }));
    await screen.findByText("1 CNY = 0.19 SGD");
    const savedData = screen.getByTestId("saved-market-data");
    const savedFX = screen.getByTestId("saved-fx-CNY/SGD");
    expect(savedFX).toHaveClass("grid-cols-[minmax(0,1fr)_auto]");
    expect(within(savedFX).getByRole("button", { name: "View history" }).parentElement).toHaveClass("row-start-1");
    expect(savedData).toHaveTextContent("CNY/SGD");
    expect(savedData).toHaveTextContent("1 CNY = 0.19 SGD");
    expect(savedData).toHaveTextContent("recorded quote dates");
    expect(savedData).toHaveTextContent(formatTimestamp("2024-01-01T00:00:00Z", "Pacific/Auckland", "en"));
  });

  it("saves a manual FX observation without changing its preference", async () => {
    appendManualFXQuote.mockResolvedValue({
      id: "fx-manual",
      baseCurrency: "SGD",
      quoteCurrency: "USD",
      rate: "1.25",
      sourceKind: "manual",
    });
    renderPage();
    await userEvent.click(await screen.findByRole("tab", { name: "FX rates" }));
    expect(screen.queryByLabelText("Base currency")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Add manual FX quote" }));
    await waitFor(() => expect(screen.getByLabelText("Base currency")).toHaveValue("USD"));
    await userEvent.selectOptions(screen.getByLabelText("Base currency"), "SGD");
    await userEvent.selectOptions(screen.getByLabelText("Quote currency"), "USD");
    await userEvent.type(screen.getByLabelText("Rate"), "1.25");
    await userEvent.click(screen.getByRole("button", { name: "Save manual FX quote" }));
    await waitFor(() => expect(appendManualFXQuote).toHaveBeenCalledWith("SGD", "USD", "1.25", ""));
    expect(screen.queryByLabelText("Base currency")).not.toBeInTheDocument();
  });

  it("groups saved data as FX then instrument type, sorted by currency", async () => {
    listInstruments.mockResolvedValue([
      { id: "etf-1", name: "QQQ", type: "etf", quoteCurrency: "USD", quoteSource: "provider" },
      { id: "stock-usd", name: "Apple", type: "stock", quoteCurrency: "USD", quoteSource: "provider" },
      { id: "stock-cny", name: "Kweichow", type: "stock", quoteCurrency: "CNY", quoteSource: "provider" },
    ]);
    listFXPreferences.mockResolvedValue([
      {
        householdId: "h1",
        currencyA: "USD",
        currencyB: "SGD",
        sourceKind: "provider",
        createdAt: "2024-01-01T00:00:00Z",
        updatedAt: "2024-01-01T00:00:00Z",
      },
      {
        householdId: "h1",
        currencyA: "CNY",
        currencyB: "SGD",
        sourceKind: "provider",
        createdAt: "2024-01-01T00:00:00Z",
        updatedAt: "2024-01-01T00:00:00Z",
      },
    ]);

    renderPage();
    const stockGroup = await screen.findByTestId("market-data-group-stock");
    const etfGroup = screen.getByTestId("market-data-group-etf");
    expect(stockGroup.compareDocumentPosition(etfGroup) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(stockGroup).getByText("Kweichow").compareDocumentPosition(within(stockGroup).getByText("Apple")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await userEvent.click(screen.getByRole("tab", { name: "FX rates" }));
    const fxGroup = await screen.findByTestId("market-data-group-fx");
    expect(
      within(fxGroup).getByTestId("saved-fx-CNY/SGD").compareDocumentPosition(within(fxGroup).getByTestId("saved-fx-SGD/USD"))
        & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("configures a provider for an FX pair without a source and refreshes it", async () => {
    overview.mockResolvedValue({ missingInputs: [{ kind: "fx_rate", baseCurrency: "CNY", quoteCurrency: "SGD" }] });
    setFXPreference.mockResolvedValue({
      householdId: "h1",
      currencyA: "CNY",
      currencyB: "SGD",
      sourceKind: "provider",
      createdAt: "2024-01-01T00:00:00Z",
      updatedAt: "2024-01-01T00:00:00Z",
    });
    refreshMissing.mockResolvedValue({ items: [{ targetKey: "fx:CNY/SGD", kind: "fx", status: "fetched" }], rateLimited: false });

    renderPage();
    await userEvent.click(await screen.findByRole("tab", { name: "FX rates" }));
    await userEvent.click(await screen.findByRole("button", { name: "Use provider" }));

    expect(setFXPreference).toHaveBeenCalledWith("CNY", "SGD", "provider");
    expect(await screen.findByTestId("refresh-results")).toHaveTextContent("CNY/SGD");
    expect(refreshMissing).toHaveBeenCalledTimes(1);
    expect(refreshAll).not.toHaveBeenCalled();
  });

  it("selects Agent for an FX pair without triggering provider refresh", async () => {
    overview.mockResolvedValue({ missingInputs: [{ kind: "fx_rate", baseCurrency: "CNY", quoteCurrency: "SGD" }] });
    setFXPreference.mockResolvedValue({ currencyA: "CNY", currencyB: "SGD", sourceKind: "agent" });
    renderPage();
    await userEvent.click(await screen.findByRole("tab", { name: "FX rates" }));
    await userEvent.click(await screen.findByRole("button", { name: "Use Agent" }));
    expect(setFXPreference).toHaveBeenCalledWith("CNY", "SGD", "agent");
    expect(refreshMissing).not.toHaveBeenCalled();
  });

  it("shows the Agent source and the quote's actual date", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Private Fund", type: "stock", quoteCurrency: "USD", quoteSource: "agent" }]);
    currentInstrumentQuote.mockResolvedValue({
      id: "q1", instrumentId: "i1", unitPrice: "12.5", currency: "USD", sourceKind: "agent", sourceKey: "agent",
      quotedAt: "2026-09-23T16:00:00Z", effectiveDate: "2026-09-24", timestampBasis: "date_label",
      createdAt: "2026-09-29T00:00:00Z", delayed: false,
    });
    renderPage();
    const row = await screen.findByTestId("saved-instrument-i1");
    expect(row).toHaveTextContent("Agent supplied");
    await waitFor(() => expect(row).toHaveTextContent("as of 2026-09-24"));
    expect(row).not.toHaveTextContent(formatTimestamp("2026-09-23T16:00:00Z", "Pacific/Auckland", "en"));
    expect(row).not.toHaveTextContent(formatTimestamp("2026-09-29T00:00:00Z", "Pacific/Auckland", "en"));
    await userEvent.click(within(row).getByRole("button", { name: /^Edit / }));
    expect(screen.queryByRole("button", { name: "Set price" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Sync" })).not.toBeInTheDocument();
  });

  it("updates latest prices without starting repair or forcing a refresh", async () => {
    renderPage();
    expect(screen.queryByRole("button", { name: /force refresh all/i })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Update latest prices" }));
    expect(refreshMissing).toHaveBeenCalledOnce();
    expect(refreshAll).not.toHaveBeenCalled();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
  });

  it("triggers StartRefreshAll and renders the per-target results", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund" }]);
    currentInstrumentQuote.mockResolvedValue({
      id: "q1",
      instrumentId: "i1",
      unitPrice: "12.5",
      currency: "USD",
      sourceKind: "manual",
      sourceKey: "",
      quotedAt: "2024-01-01T00:00:00Z",
      createdAt: "2024-01-01T00:00:00Z",
      delayed: false,
    });
    currentFXQuote.mockResolvedValue(null);
    refreshAll.mockResolvedValue({
      items: [
        { targetKey: "instrument:i1", kind: "instrument", status: "fetched" },
        { targetKey: "fx:SGD/USD", kind: "fx", status: "skipped", errorCode: "unavailable" },
      ],
      rateLimited: false,
    });
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await userEvent.click(await screen.findByRole("button", { name: /force refresh all/i }));
    const results = await screen.findByTestId("refresh-results");
    expect(results).toHaveTextContent("Global Equity Fund");
    expect(results).toHaveTextContent("Updated");
    expect(results).toHaveTextContent("Latest: US$12.50");
    expect(results).toHaveTextContent("SGD/USD");
    expect(results).toHaveTextContent("No saved value yet");
    expect(results).toHaveTextContent("No provider is configured for this target.");
  });

  it("cancels an active refresh and ignores its completion", async () => {
    let releaseRefresh: (() => void) | undefined;
    refreshAll.mockImplementation(() => new Promise((resolve) => {
      releaseRefresh = () => resolve({ items: [], rateLimited: false });
    }));
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await userEvent.click(await screen.findByRole("button", { name: /force refresh all/i }));
    const cancelButton = await screen.findByRole("button", { name: "Cancel refresh" });
    await userEvent.click(cancelButton);
    expect(cancelRefresh).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole("status")).toHaveTextContent("Refresh cancelled");
    releaseRefresh?.();
    expect(screen.queryByTestId("refresh-results")).not.toBeInTheDocument();
  });

  it("shows an empty state when there are no refresh targets", async () => {
    listInstruments.mockResolvedValue([]);
    refreshAll.mockResolvedValue({ items: [], rateLimited: false });
    renderPage();
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await userEvent.click(await screen.findByRole("button", { name: /force refresh all/i }));
    expect(await screen.findByText("No saved market data needs refreshing.")).toBeInTheDocument();
  });

  it("opens local quote history without calling a provider", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider" }]);
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("button", { name: "View history" }));
    expect(await screen.findByRole("heading", { name: "Global Equity Fund price history" })).toBeInTheDocument();
    expect(await screen.findByText("No local history is saved yet.")).toBeInTheDocument();
  });

  it("filters local quote history to Agent observations", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Private Fund", type: "stock", quoteCurrency: "USD", quoteSource: "agent" }]);
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("button", { name: "View history" }));
    await userEvent.click(await screen.findByRole("button", { name: "Agent supplied" }));
    await waitFor(() => expect(instrumentQuoteSeries).toHaveBeenCalledWith("i1", expect.any(String), "agent"));
  });

  it("labels Agent unit NAV history by source date", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Private Fund", type: "mutual_fund", quoteCurrency: "USD", quoteSource: "agent" }]);
    const point = { quotedAt: "2026-09-27T16:00:00Z", effectiveDate: "2026-09-28", timestampBasis: "date_label", observationKind: "close", priceBasis: "agent_unit_nav_v1", value: "1.0197", sourceKind: "agent", sourceKey: "agent", delayed: false };
    instrumentQuoteSeries.mockResolvedValue({ range: "30d", points: [point], observations: [point], outsideRange: false });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("button", { name: "View history" }));
    await userEvent.click(await screen.findByText("View data table"));
    expect(screen.getByText("Unit NAV")).toBeInTheDocument();
    expect(screen.getAllByText("2026-09-28").length).toBeGreaterThan(0);
    expect(screen.queryByText(formatTimestamp("2026-09-27T16:00:00Z", "Pacific/Auckland", "en"))).not.toBeInTheDocument();
  });

  it("offers show-all when local facts exist outside the selected range", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider" }]);
    instrumentQuoteSeries.mockResolvedValue({ range: "30d", points: [], observations: [], outsideRange: true });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("button", { name: "View history" }));
    expect(await screen.findByText("No local observations in this range.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Show all history" })).toBeInTheDocument();
  });

  it("loads swapped FX history as a new directional series instead of the sorted pair cache", async () => {
    listFXPreferences.mockResolvedValue([
      {
        householdId: "h1",
        currencyA: "CNY",
        currencyB: "USD",
        sourceKind: "provider",
        createdAt: "2024-01-01T00:00:00Z",
        updatedAt: "2024-01-01T00:00:00Z",
      },
    ]);
    fxQuoteSeries.mockImplementation(async (base: string, quote: string) => {
      if (base === "USD" && quote === "CNY") {
        return {
          range: "30d",
          baseCurrency: "USD",
          quoteCurrency: "CNY",
          points: [
            { quotedAt: "2026-08-20T00:00:00Z", value: "7", sourceKind: "manual", sourceKey: "", delayed: false },
          ],
          observations: [
            { quotedAt: "2026-08-20T00:00:00Z", value: "7", sourceKind: "manual", sourceKey: "", delayed: false },
          ],
          outsideRange: false,
        };
      }
      return {
        range: "30d",
        baseCurrency: "CNY",
        quoteCurrency: "USD",
        points: [
          { quotedAt: "2026-08-20T00:00:00Z", value: "0.14", sourceKind: "manual", sourceKey: "", delayed: false },
          { quotedAt: "2026-08-21T00:00:00Z", value: "0.15", sourceKind: "provider", sourceKey: "frankfurter", delayed: true },
        ],
        observations: [
          { quotedAt: "2026-08-21T00:00:00Z", value: "0.15", sourceKind: "provider", sourceKey: "frankfurter", delayed: true },
          { quotedAt: "2026-08-20T00:00:00Z", value: "0.14", sourceKind: "manual", sourceKey: "", delayed: false },
        ],
        outsideRange: false,
      };
    });

    renderPage();
    await userEvent.click(await screen.findByRole("tab", { name: "FX rates" }));
    await userEvent.click(await screen.findByRole("button", { name: "View history" }));
    expect(await screen.findByRole("heading", { name: "CNY/USD rate history" })).toBeInTheDocument();
    expect(fxQuoteSeries).toHaveBeenCalledWith("CNY", "USD", expect.stringMatching(/^\d{4}-\d{2}-\d{2}:\d{4}-\d{2}-\d{2}$/), "all");
    await userEvent.click(screen.getByText("View data table"));
    expect(screen.getByText("Provider · frankfurter")).toBeInTheDocument();
    expect(screen.getAllByText("Delayed").length).toBeGreaterThan(0);
    expect(screen.getByText("Not delayed")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Swap direction" }));
    expect(await screen.findByRole("heading", { name: "USD/CNY rate history" })).toBeInTheDocument();
    expect(fxQuoteSeries).toHaveBeenCalledWith("USD", "CNY", expect.stringMatching(/^\d{4}-\d{2}-\d{2}:\d{4}-\d{2}-\d{2}$/), "all");
    expect(fxQuoteSeries.mock.calls[0]?.slice(0, 2)).toEqual(["CNY", "USD"]);
    expect(fxQuoteSeries.mock.calls[1]?.slice(0, 2)).toEqual(["USD", "CNY"]);
    expect(screen.getAllByText(/recorded quote dates/i).length).toBeGreaterThan(0);
  });

  it("filters instruments by search without dropping management actions", async () => {
    listInstruments.mockResolvedValue([
      { id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider", symbol: "GEF" },
      { id: "i2", name: "Cash Fund", quoteCurrency: "CNY", quoteSource: "manual" },
    ]);
    renderPage();
    await screen.findByText("Global Equity Fund");
    await userEvent.type(screen.getByLabelText("Search instruments"), "cash");
    expect(screen.queryByText("Global Equity Fund")).not.toBeInTheDocument();
    expect(screen.getByText("Cash Fund")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add instrument" })).toBeInTheDocument();
  });

  it("previews and starts a workspace sync then restores progress", async () => {
    getCurrentSyncJob.mockResolvedValue({ jobId: "" });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: "More actions" }));
    await userEvent.click(await screen.findByRole("button", { name: "Sync and repair" }));
    expect(await screen.findByTestId("sync-preview")).toHaveTextContent("3 estimated provider requests");
    expect(screen.getByTestId("sync-work-details")).toHaveTextContent("QQQM");
    expect(screen.getByTestId("sync-work-details")).toHaveTextContent("2026-09-07 – 2026-09-17");
    expect(screen.getByTestId("sync-work-details")).toHaveTextContent("yahoo_finance");
    expect(previewSync).toHaveBeenCalledWith({ scope: "repair_all", forceRecheck: false });
    await userEvent.click(screen.getByRole("button", { name: "Start sync" }));
    expect(startSync).toHaveBeenCalledWith({ scope: "repair_all", forceRecheck: false }, "review-1");
    expect(await screen.findByTestId("sync-progress")).toHaveTextContent("Historical prices");
    expect(screen.getByTestId("sync-progress")).toHaveTextContent("1 / 2");
    expect(await screen.findByTestId("sync-work-details")).toHaveTextContent("Querying");
    expect(screen.getByTestId("sync-work-details")).toHaveTextContent("QQQM");
    await userEvent.click(screen.getByRole("button", { name: "Cancel sync" }));
    expect(cancelSyncJob).toHaveBeenCalledWith("job-1");
  });

  it("does not treat a single-instrument sync as Repair All", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider" }]);
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("button", { name: "Sync" }));
    expect(startSync).toHaveBeenCalledWith({ scope: "instrument", instrumentId: "i1" });
    expect(startSync).not.toHaveBeenCalledWith(expect.objectContaining({ scope: "repair_all" }));
  });
  it("explains the focused holding overflow without offering quote repair", async () => {
    renderPage({
      kind: "incomplete_valuation", accountId: "broker", instrumentId: "i1", label: "Family brokerage · Equity fund",
      reason: "holding_amount_out_of_range", action: "instrument_editor", executable: false,
    });
    const detail = await screen.findByRole("region", { name: "View gap" });
    expect(detail).toHaveTextContent("Family brokerage · Equity fund");
    expect(detail).toHaveTextContent("Holding amount exceeds the supported range. Check the quantity and price.");
    expect(detail).not.toHaveTextContent("Unknown");
    expect(within(detail).queryByRole("button", { name: "Preview repair" })).not.toBeInTheDocument();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
    expect(refreshAll).not.toHaveBeenCalled();
  });

  it("does not offer targeted repair for unsupported coverage", async () => {
    renderPage({ currencyA: "USD", currencyB: "CNY", action: "none", executable: false });
    expect(await screen.findByText(/Automatic repair is unavailable/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Preview repair" })).not.toBeInTheDocument();
    expect(previewSync).not.toHaveBeenCalled();
  });
  it.each(["Preview repair", "View history"])("returns focus to the gap card's %s after Escape", async (name) => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Global Equity Fund", quoteCurrency: "USD", quoteSource: "provider" }]);
    renderPage({ instrumentId: "i1", action: "repair", executable: true });
    const detail = await screen.findByRole("region", { name: "View gap" });
    const trigger = within(detail).getByRole("button", { name });
    await waitFor(() => expect(trigger).toBeEnabled());

    // WebKit button clicks can invoke the action without moving DOM focus.
    fireEvent.click(trigger);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");

    await waitFor(() => expect(trigger).toHaveFocus());
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(startSync).not.toHaveBeenCalled();
  });
  it("disables confirmation when targeted preview has no executable work", async () => {
    previewSync.mockResolvedValue({ reviewId: "review-1", estimatedRequestCount: 0, snapshotWorkEstimate: 0, items: [], unresolved: [] });
    renderPage({ currencyA: "USD", currencyB: "CNY", action: "repair", executable: true });
    await userEvent.click(await screen.findByRole("button", { name: "Preview repair" }));
    expect(await screen.findByText(/No executable repair work/)).toBeInTheDocument();
    expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Repair" })).toBeDisabled();
    expect(startSync).not.toHaveBeenCalled();
  });
  it("sends the focused manual FX date unchanged to the backend", async () => {
    appendManualFXQuote.mockResolvedValue({});
    renderPage({ currencyA: "USD", currencyB: "CNY", action: "manual_entry", rangeStart: "2026-09-01", rangeEnd: "2026-09-02" });
    await userEvent.click(await screen.findByRole("button", { name: "Add manual data" }));
    await userEvent.type(screen.getByLabelText("Rate"), "7");
    expect(screen.getByLabelText("Rate")).toHaveAccessibleDescription("1 USD = 7 CNY");
    await userEvent.click(screen.getByRole("button", { name: /save manual FX/i }));
    await waitFor(() => expect(appendManualFXQuote).toHaveBeenCalledWith("USD", "CNY", "7", "2026-09-01"));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(screen.getByRole("button", { name: "Add manual data" })).toHaveFocus();
  });

});


it("retains original-currency prices in the history table without treating them as current-currency prices", async () => {
  listInstruments.mockResolvedValue([{ id: "i1", name: "Synthetic fund", type: "mutual_fund", quoteCurrency: "USD", quoteSource: "agent" }]);
  const point={ quotedAt: "2026-09-28T00:00:00Z", effectiveDate: "2026-09-28", timestampBasis: "date_label", observationKind: "close", priceBasis: "agent_unit_nav_v1", value: "1.1066", currency: "USD", sourceKind: "agent", sourceKey: "agent", delayed: false };
  const old={...point,quotedAt:"2026-09-01T00:00:00Z",effectiveDate:"2026-09-01",value:"123.456",currency:"JPY"};
  instrumentQuoteSeries.mockResolvedValue({range:"all",points:[old,point],observations:[point,old],outsideRange:false});
  renderPage();
  await userEvent.click(await screen.findByRole("button",{name:"Edit Synthetic fund"}));
  await userEvent.click(await screen.findByRole("button",{name:"View history"}));
  expect(await screen.findByText(/Historical observations in other currencies/)).toBeInTheDocument();
  await userEvent.click(screen.getByText("View data table"));
  expect(screen.getByText("US$1.1066")).toBeInTheDocument();
  expect(screen.getByText("JP¥123.456")).toBeInTheDocument();
});
