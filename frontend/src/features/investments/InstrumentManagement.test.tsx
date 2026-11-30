import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test/queryClient";
import type { HealthFocus } from "@/app/navigation";
import { NavigationContext } from "@/app/NavigationContext";
import i18n from "@/i18n";
import { InstrumentManagement } from "./InstrumentManagement";
import { TEST_CATALOG, selectValues } from "@/test/catalog";

const listInstruments = vi.fn();
const createInstrument = vi.fn();
const updateInstrument = vi.fn();
const archiveInstrument = vi.fn().mockResolvedValue(undefined);
const currentInstrumentQuote = vi.fn();
const appendManualQuote = vi.fn();
const setClosedDate = vi.fn();
const searchInstruments = vi.fn();

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/instrument", () => ({
  Service: {
    ListInstruments: (...args: unknown[]) => listInstruments(...args),
    CreateInstrument: (...args: unknown[]) => createInstrument(...args),
    UpdateInstrument: (...args: unknown[]) => updateInstrument(...args),
    ArchiveInstrument: (...args: unknown[]) => archiveInstrument(...args),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/quote", () => ({
  Service: {
    SetInstrumentClosedDate: (...args: unknown[]) => setClosedDate(...args),
    AppendManualInstrumentQuote: (...args: unknown[]) => appendManualQuote(...args),
    CurrentInstrumentQuote: (...args: unknown[]) => currentInstrumentQuote(...args),
  },
}));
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
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/settings", () => ({
  Service: {
    SupportedCurrencies: () => Promise.resolve(["USD", "CNY", "SGD"]),
    Load: () => Promise.resolve({ timezone: "UTC" }),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/catalog", async () => {
  const { TEST_CATALOG } = await import("@/test/catalog");
  return { Service: { Catalog: () => Promise.resolve(TEST_CATALOG) } };
});
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/marketdata", () => ({
  Service: {
    CoinGeckoQuoteCurrencies: () => Promise.resolve(["USD", "CNY", "SGD"]),
    SearchInstruments: (...args: unknown[]) => searchInstruments(...args),
  },
}));
vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/liquidity", () => ({
  Service: { ListProducts: () => Promise.resolve([]), Overview: vi.fn() },
}));

function renderManagement(enableSearch = false, focus?: HealthFocus, focusRequestId = 0) {
  const queryClient = createTestQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <InstrumentManagement pageId="market-data" active enableSearch={enableSearch} focus={focus} focusRequestId={focusRequestId} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  listInstruments.mockReset();
  createInstrument.mockReset();
  updateInstrument.mockReset();
  archiveInstrument.mockClear();
  appendManualQuote.mockReset();
  setClosedDate.mockReset().mockResolvedValue({ snapshotStatus: "not_started" });
  currentInstrumentQuote.mockReset();
  searchInstruments.mockReset();
  searchInstruments.mockResolvedValue([]);
  appendManualQuote.mockResolvedValue({ id: "q1", instrumentId: "i1", unitPrice: "131.70" });
  currentInstrumentQuote.mockResolvedValue(null);
  listInstruments.mockResolvedValue([]);
  createInstrument.mockResolvedValue({ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "manual" });
  updateInstrument.mockResolvedValue({ id: "i1", name: "NVIDIA Corp", quoteCurrency: "USD", quoteSource: "manual" });
});

describe("InstrumentManagement", () => {
  it.each(["market-data", "portfolio"])("returns focus to the %s row that opened the editor", async pageId => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Synthetic fund", type: "stock", quoteCurrency: "USD", quoteSource: "manual" }]);
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <InstrumentManagement pageId={pageId} active enableSearch browseAll={pageId === "portfolio"} />
      </QueryClientProvider>,
    );

    const edit = await screen.findByRole("button", { name: "Edit Synthetic fund" });
    screen.getByRole("textbox", { name: "Search instruments" }).focus();
    // WebKit can click a button without moving DOM focus to it.
    fireEvent.click(edit);
    const editor = await screen.findByRole("dialog", { name: "Edit instrument" });
    await user.click(within(editor).getByRole("tab", { name: "Set price" }));
    await user.click(within(editor).getByLabelText("Unit price (USD)"));
    await user.keyboard("{Escape}");

    await waitFor(() => expect(edit).toHaveFocus());
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("dialog", { name: "Edit instrument" })).toBeVisible();
    expect(screen.getByRole("tab", { name: "Set price" })).toHaveAttribute("aria-selected", "false");
    expect(appendManualQuote).not.toHaveBeenCalled();
  });

  it.each([
    ["market-data", "data"],
    ["portfolio", "holdings"],
  ] as const)("opens instrument details in the %s context's %s section", async (pageId, section) => {
    listInstruments.mockResolvedValue([{ id: "synthetic-instrument", name: "Synthetic fund", type: "etf", quoteCurrency: "USD", quoteSource: "manual" }]);
    const open = vi.fn();
    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <NavigationContext.Provider value={{ open, openHealth: vi.fn() }}>
          <InstrumentManagement pageId={pageId} active enableSearch={pageId === "market-data"} browseAll={pageId === "portfolio"} />
        </NavigationContext.Provider>
      </QueryClientProvider>,
    );
    await userEvent.click(await screen.findByRole("button", { name: "Open Synthetic fund details" }));
    expect(open).toHaveBeenCalledWith({ page: "instrument-detail", instrumentId: "synthetic-instrument", section });
  });

  it("clears an unrelated search for repair focus, reopens the editor, and restores the previous search on Back", async () => {
    const catalog = Array.from({ length: 64 }, (_, index) => ({
      id: `instrument-${index}`, name: `Synthetic instrument ${index}`, type: "stock", quoteCurrency: "USD", quoteSource: "manual",
    }));
    catalog[0] = { ...catalog[0], id: "qaf0", name: "QAF0" };
    catalog[1] = { ...catalog[1], id: "qaspr", name: "QASPR" };
    listInstruments.mockResolvedValue(catalog);
    const view = renderManagement(true, undefined, 1);
    const search = await screen.findByRole("textbox", { name: i18n.t("marketData.searchInstruments") });
    await userEvent.type(search, "QAF0");
    expect(await screen.findByText("QAF0")).toBeInTheDocument();
    expect(screen.queryByText("QASPR")).not.toBeInTheDocument();

    view.rerender(
      <QueryClientProvider client={createTestQueryClient()}>
        <InstrumentManagement pageId="market-data" active enableSearch focus={{ instrumentId: "qaspr", action: "repair" }} focusRequestId={2} />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Search instruments" })).toHaveValue(""));
    expect(await screen.findByText("QASPR")).toBeInTheDocument();
    expect(screen.queryByText("QAF0")).not.toBeInTheDocument();

    const qasprRow = screen.getByText("QASPR").closest("li");
    await userEvent.click(within(qasprRow!).getByRole("button", { name: /^Edit / }));
    expect(await screen.findByRole("form", { name: "Instrument form" })).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("form", { name: "Instrument form" })).not.toBeInTheDocument());
    await userEvent.click(within(screen.getByText("QASPR").closest("li")!).getByRole("button", { name: /^Edit / }));
    expect(await screen.findByRole("form", { name: "Instrument form" })).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");

    view.rerender(
      <QueryClientProvider client={createTestQueryClient()}>
        <InstrumentManagement pageId="market-data" active enableSearch focusRequestId={1} />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(screen.getByRole("textbox", { name: "Search instruments" })).toHaveValue("QAF0"));
    expect(await screen.findByText("QAF0")).toBeInTheDocument();
    expect(screen.queryByText("QASPR")).not.toBeInTheDocument();
  });

  it.each(["en"])("distinguishes an empty catalog from a search with no matches in %s", async language => {
    await i18n.changeLanguage(language);
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "manual" }]);
    const view = renderManagement(true);
    const search = await screen.findByRole("textbox", { name: i18n.t("marketData.searchInstruments") });
    await userEvent.type(search, "no-such-instrument");
    expect(await screen.findByText(i18n.t("marketData.noInstrumentMatches"))).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("portfolio.noInstruments"))).not.toBeInTheDocument();

    view.unmount();
    listInstruments.mockResolvedValue([]);
    renderManagement(true);
    expect(await screen.findByText(i18n.t("portfolio.noInstruments"))).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("marketData.noInstrumentMatches"))).not.toBeInTheDocument();
  });

  it("keeps the holding overflow diagnosis visible inside the focused editor", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Equity fund", type: "stock", quoteCurrency: "USD", quoteSource: "manual" }]);
    renderManagement(true, {
      instrumentId: "i1", accountId: "broker", label: "Family brokerage · Equity fund",
      reason: "holding_amount_out_of_range", action: "instrument_editor", executable: false,
    });
    const editor = await screen.findByRole("dialog", { name: "Edit instrument" });
    expect(editor).toHaveTextContent("Family brokerage · Equity fund");
    expect(editor).toHaveTextContent("Holding amount exceeds the supported range. Check the quantity and price.");
    expect(editor).not.toHaveTextContent("Unknown");
    expect(createInstrument).not.toHaveBeenCalled();
    expect(updateInstrument).not.toHaveBeenCalled();
    expect(appendManualQuote).not.toHaveBeenCalled();
  });

  it("shows the latest saved instrument price in the instrument list", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "provider" }]);
    currentInstrumentQuote.mockResolvedValue({
      id: "q1",
      instrumentId: "i1",
      unitPrice: "131.70",
      currency: "USD",
      sourceKind: "provider",
      sourceKey: "yahoo_finance",
      quotedAt: "2024-01-01T00:00:00Z",
      createdAt: "2024-01-01T00:00:00Z",
      delayed: true,
    });

    renderManagement();

    expect(await screen.findByText("Latest: US$131.70")).toBeInTheDocument();
  });

  it("groups instruments by type and sorts by currency then name", async () => {
    listInstruments.mockResolvedValue([
      { id: "etf-1", name: "QQQ", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
      { id: "stock-usd", name: "Apple", type: "stock", quoteCurrency: "USD", quoteSource: "manual" },
      { id: "stock-cny", name: "Kweichow", type: "stock", quoteCurrency: "CNY", quoteSource: "manual" },
    ]);

    renderManagement();
    const stockGroup = await screen.findByTestId("instrument-type-group-stock");
    const etfGroup = screen.getByTestId("instrument-type-group-etf");
    expect(stockGroup.compareDocumentPosition(etfGroup) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(stockGroup).getByText("Kweichow").compareDocumentPosition(within(stockGroup).getByText("Apple")) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("shows the ticker first and the legal name in smaller text", async () => {
    listInstruments.mockResolvedValue([{
      id: "i1",
      name: "Alpha Architect 1-3 Month Box ETF",
      symbol: "BOXX",
      type: "etf",
      quoteCurrency: "USD",
      quoteSource: "provider",
    }]);

    renderManagement();

    expect(await screen.findByText("BOXX")).toBeInTheDocument();
    expect(screen.getByText("Alpha Architect 1-3 Month Box ETF")).toBeInTheDocument();
    expect(screen.getByText("BOXX").className).toContain("font-medium");
    expect(screen.getByText("Alpha Architect 1-3 Month Box ETF").className).toContain("text-xs");
  });

  it("creates an Instrument with manual quote source", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await waitFor(() => expect(within(form).getByLabelText("Name")).toHaveFocus());
    await userEvent.keyboard("NVIDIA");
    expect(within(form).getByLabelText("Name")).toHaveValue("NVIDIA");
    expect(within(form).getByLabelText("Currency").tagName).toBe("SELECT");
    await userEvent.selectOptions(within(form).getByLabelText("Quote source"), "manual");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));

    expect(createInstrument).toHaveBeenCalledWith(
      expect.objectContaining({ name: "NVIDIA", quoteCurrency: "USD", quoteSource: "manual" }),
    );
  });

  it("creates an Agent-only instrument without an external provider", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    expect(selectValues(within(form).getByLabelText("Quote source"))).toEqual(TEST_CATALOG.quoteSources);
    await userEvent.selectOptions(within(form).getByLabelText("Quote source"), "agent");
    expect(within(form).queryByLabelText("Provider key")).not.toBeInTheDocument();
    await userEvent.type(within(form).getByLabelText("Name"), "Private Fund");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
    expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({
      name: "Private Fund", quoteSource: "agent", providerKey: undefined, providerSymbol: undefined,
    }));
  });

  it("retains a provider binding when an existing instrument selects Agent", async () => {
    listInstruments.mockResolvedValue([{
      id: "i1", name: "NVIDIA", type: "stock", quoteCurrency: "USD", quoteSource: "provider",
      providerKey: "yahoo_finance", providerSymbol: "NVDA",
    }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.selectOptions(within(form).getByLabelText("Quote source"), "agent");
    expect(within(form).queryByLabelText("Provider key")).not.toBeInTheDocument();
    await userEvent.click(within(form).getByRole("button", { name: "Save" }));
    expect(updateInstrument).toHaveBeenCalledWith("i1", expect.objectContaining({
      quoteSource: "agent", providerKey: "yahoo_finance", providerSymbol: "NVDA",
    }));
  });

  it("edits Instrument identity while keeping currency read-only", async () => {
    listInstruments.mockResolvedValue([{
      id: "i1",
      householdId: "h1",
      name: "NVIDIA",
      type: "stock",
      quoteCurrency: "USD",
      symbol: "NVDA",
      marketCode: "NASDAQ",
      countryCode: "US",
      isin: "US67066G1040",
      note: "Old note",
      iconKey: "stock",
      sortOrder: 0,
      quoteSource: "manual",
      createdAt: "",
      updatedAt: "",
    }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    expect(within(form).getByLabelText("Currency")).toHaveAttribute("readonly");
    expect(within(form).getByLabelText("Currency")).toHaveValue("USD");
    const name = within(form).getByLabelText("Name");
    await userEvent.clear(name);
    await userEvent.type(name, "NVIDIA Corp");
    const symbol = within(form).getByLabelText("Security symbol");
    await userEvent.clear(symbol);
    await userEvent.type(symbol, "NVDA.O");
    await userEvent.selectOptions(within(form).getByLabelText("Country / region"), "SG");
    await userEvent.selectOptions(within(form).getByLabelText("Trading market"), "SGX");
    await userEvent.click(within(form).getByRole("button", { name: "Save" }));

    expect(updateInstrument).toHaveBeenCalledWith("i1", expect.objectContaining({
      replace: true,
      quoteCurrency: "USD",
      name: "NVIDIA Corp",
      symbol: "NVDA.O",
      marketCode: "SGX",
      countryCode: "SG",
      isin: "US67066G1040",
      note: "Old note",
    }));
  });

  it("archives an Instrument after confirming the AlertDialog", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "manual" }]);
    renderManagement();
    await screen.findByText("NVIDIA");
    expect(screen.queryByRole("button", { name: "Archive" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /^Edit / }));
    await userEvent.click(screen.getByRole("button", { name: "Archive" }));
    const cancelledDialog = await screen.findByRole("alertdialog");
    await userEvent.click(within(cancelledDialog).getByRole("button", { name: "Cancel" }));
    expect(archiveInstrument).not.toHaveBeenCalled();
    expect(screen.getByRole("form", { name: "Instrument form" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Archive" }));
    const dialog = await screen.findByRole("alertdialog");
    await userEvent.click(within(dialog).getByRole("button", { name: "Archive" }));
    expect(archiveInstrument).toHaveBeenCalledWith("i1", true);
    await waitFor(() => expect(screen.queryByRole("form", { name: "Instrument form" })).not.toBeInTheDocument());
  });

  it.each(["agent", "provider", "manual"])("records a closed date with the real calendar for %s pricing and keeps retry identity", async (quoteSource) => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "Synthetic closure", type: "stock", quoteCurrency: "USD", quoteSource }]);
    setClosedDate.mockRejectedValueOnce(new Error("Synthetic failure"));
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    await userEvent.click(screen.getByRole("tab", { name: "Set closed day" }));
    const save = await screen.findByRole("button", { name: "Set closed day" });
    expect(save).toBeDisabled();
    await userEvent.click(screen.getByLabelText("Closed date"));
    const days = screen.getAllByRole("gridcell").flatMap((cell) => Array.from(cell.querySelectorAll("button"))).filter((button) => !button.disabled);
    expect(days.length).toBeGreaterThan(0);
    await userEvent.click(days[0]);
    await userEvent.click(save);
    await screen.findByRole("alert");
    await userEvent.click(save);
    await waitFor(() => expect(setClosedDate).toHaveBeenCalledTimes(2));
    expect(setClosedDate.mock.calls[0]).toEqual(setClosedDate.mock.calls[1]);
    expect(setClosedDate.mock.calls[0]).toEqual([expect.stringMatching(/^[0-9a-f-]{36}$/), "i1", expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/)]);
    expect(appendManualQuote).not.toHaveBeenCalled();
    expect(updateInstrument).not.toHaveBeenCalled();
  });

  it("saves a manual instrument quote from Set price", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "manual" }]);
    renderManagement();
    await screen.findByText("NVIDIA");
    expect(screen.queryByRole("button", { name: "Icon" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Set price" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /^Edit / }));
    await userEvent.click(await screen.findByRole("tab", { name: "Set price" }));
    await userEvent.type(await screen.findByLabelText("Unit price (USD)"), "131.70");
    const priceButtons = screen.getAllByRole("button", { name: "Set price" });
    await userEvent.click(priceButtons[priceButtons.length - 1]);
    expect(appendManualQuote).toHaveBeenCalledWith("i1", "131.70", "", false);
  });

  it("keeps manual quote entry available without changing a provider preference", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", quoteCurrency: "USD", quoteSource: "provider" }]);
    renderManagement();
    await screen.findByText("NVIDIA");
    await userEvent.click(screen.getByRole("button", { name: /^Edit / }));
    expect(await screen.findByRole("tab", { name: "Set price" })).toBeInTheDocument();
  });

  it("renders provider key options from the catalog when quote source is provider", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.selectOptions(within(form).getByLabelText("Quote source"), "provider");
    await waitFor(() => {
      expect(selectValues(within(form).getByLabelText("Provider key"))).toEqual(TEST_CATALOG.instrumentProviders.filter((provider) => provider !== "coingecko"));
    });
    expect(within(form).queryByPlaceholderText(/yahoo_finance/i)).not.toBeInTheDocument();
  });

  it("submits the catalog provider key when quote source is provider", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.type(within(form).getByLabelText("Name"), "NVIDIA");
    await userEvent.selectOptions(within(form).getByLabelText("Quote source"), "provider");
    await userEvent.type(within(form).getByLabelText("Quote lookup symbol"), "NVDA");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));

    expect(createInstrument).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "NVIDIA",
        quoteSource: "provider",
        providerKey: "yahoo_finance",
        providerSymbol: "NVDA",
      }),
    );
  });

  it("renders instrument type options from the catalog only", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await waitFor(() => {
      expect(selectValues(within(form).getByLabelText("Type"))).toEqual(TEST_CATALOG.instrumentTypes);
    });
  });

  it("places name, then type, then icon, and labels markets as code plus short name", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    const name = await within(form).findByLabelText("Name");
    const type = within(form).getByLabelText("Type");
    const icon = within(form).getByLabelText("Choose icon");
    expect(name.compareDocumentPosition(type) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(type.compareDocumentPosition(icon) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(form).getByRole("option", { name: "NASDAQ - Nasdaq" })).toBeInTheDocument();
    expect(within(form).getByRole("option", { name: "NYSE - New York" })).toBeInTheDocument();
    expect(within(form).getByRole("option", { name: "ARCA - NYSE Arca" })).toBeInTheDocument();
    expect(within(form).getByRole("option", { name: "BZX - Cboe BZX" })).toBeInTheDocument();
    expect(within(form).getByRole("option", { name: "HKEX - Hong Kong" })).toBeInTheDocument();
  });

  it("filters markets by country and fills country when a market is chosen", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await waitFor(() => expect(within(form).getByLabelText("Trading market")).toBeEnabled());
    await userEvent.selectOptions(within(form).getByLabelText("Country / region"), "US");
    expect(selectValues(within(form).getByLabelText("Trading market"))).toEqual(["", "NASDAQ", "NYSE", "AMEX", "ARCA", "BZX", "EDGX", "IEX"]);
    await userEvent.selectOptions(within(form).getByLabelText("Trading market"), "NASDAQ");
    expect(within(form).getByLabelText("Country / region")).toHaveValue("US");
    await userEvent.selectOptions(within(form).getByLabelText("Country / region"), "CN");
    expect(within(form).getByLabelText("Trading market")).toHaveValue("");
    expect(selectValues(within(form).getByLabelText("Trading market"))).toEqual(["", "SSE", "SZSE", "BSE"]);
    await userEvent.selectOptions(within(form).getByLabelText("Country / region"), "");
    await userEvent.selectOptions(within(form).getByLabelText("Trading market"), "HKEX");
    expect(within(form).getByLabelText("Country / region")).toHaveValue("HK");
  });

  it("defaults stock and ETF quote source to Yahoo provider", async () => {
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await waitFor(() => {
      expect(within(form).getByLabelText("Quote source")).toHaveValue("provider");
      expect(within(form).getByLabelText("Provider key")).toHaveValue("yahoo_finance");
    });
    expect(within(form).getByLabelText("Search Yahoo")).toBeInTheDocument();
    await userEvent.selectOptions(within(form).getByLabelText("Type"), "etf");
    await waitFor(() => {
      expect(within(form).getByLabelText("Quote source")).toHaveValue("provider");
      expect(within(form).getByLabelText("Provider key")).toHaveValue("yahoo_finance");
    });
    await userEvent.selectOptions(within(form).getByLabelText("Type"), "crypto");
    await waitFor(() => expect(within(form).getByLabelText("Quote source")).toHaveValue("provider"));
    expect(within(form).getByLabelText("Search cryptocurrency")).toBeInTheDocument();
    expect(within(form).queryByLabelText("Search Yahoo")).not.toBeInTheDocument();
  });

  it("keeps edit currency fixed when selecting a search result in another currency", async () => {
    listInstruments.mockResolvedValue([{ id: "i1", name: "NVIDIA", type: "stock", quoteCurrency: "USD", quoteSource: "provider", providerKey: "yahoo_finance", providerSymbol: "NVDA" }]);
    searchInstruments.mockResolvedValue([{ providerKey: "yahoo_finance", providerSymbol: "NVDA", name: "NVIDIA Corporation", symbol: "NVDA", type: "stock", marketCode: "NASDAQ", countryCode: "US", quoteCurrency: "CNY", exchange: "NASDAQ" }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: /^Edit / }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.type(within(form).getByLabelText("Search Yahoo"), "NVDA");
    // Wait for the debounced request before spending the option lookup's
    // deadline on its response and accessible rendering.
    await waitFor(() => expect(searchInstruments).toHaveBeenLastCalledWith("NVDA", "stock"));
    await userEvent.click(await within(form).findByRole("option", { name: "NVDA · NVIDIA Corporation · NASDAQ" }));
    expect(within(form).getByLabelText("Currency")).toHaveValue("USD");
    expect(within(form).getByLabelText("Currency")).toHaveAttribute("readonly");
    await userEvent.click(within(form).getByRole("button", { name: "Save" }));
    expect(updateInstrument).toHaveBeenCalledWith("i1", expect.objectContaining({ quoteCurrency: "USD", name: "NVIDIA Corporation" }));
  });

  it("selects CoinGecko coin IDs and a non-USD quote currency", async () => {
    searchInstruments.mockResolvedValue([{ providerKey: "coingecko", providerSymbol: "bitcoin", name: "Bitcoin", symbol: "BTC", type: "crypto", marketCode: "CRYPTO", quoteCurrency: "USD", exchange: "CoinGecko" }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.selectOptions(within(form).getByLabelText("Type"), "crypto");
    await userEvent.type(within(form).getByLabelText("Search cryptocurrency"), "BTC");
    await waitFor(() => expect(searchInstruments).toHaveBeenLastCalledWith("BTC", "crypto"));
    await userEvent.click(await within(form).findByRole("option", { name: "BTC · Bitcoin · bitcoin" }));
    expect(searchInstruments).toHaveBeenCalledWith("BTC", "crypto");
    expect(within(form).getByLabelText("Provider key")).toHaveValue("coingecko");
    expect(within(form).getByLabelText("Quote lookup symbol")).toHaveValue("bitcoin");
    await userEvent.selectOptions(within(form).getByLabelText("Currency"), "CNY");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
    await waitFor(() => expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({
      type: "crypto", name: "Bitcoin", symbol: "BTC", providerKey: "coingecko", providerSymbol: "bitcoin", quoteCurrency: "CNY",
    })));
  });

  it("fills identity fields from a Yahoo search result", async () => {
    searchInstruments.mockResolvedValue([{
      providerKey: "yahoo_finance",
      providerSymbol: "NVDA",
      name: "NVIDIA Corporation",
      symbol: "NVDA",
      type: "stock",
      marketCode: "NASDAQ",
      countryCode: "US",
      quoteCurrency: "USD",
      exchange: "NASDAQ",
    }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.type(within(form).getByLabelText("Search Yahoo"), "NVDA");
    await waitFor(() => expect(searchInstruments).toHaveBeenLastCalledWith("NVDA", "stock"));
    const option = await within(form).findByRole("option", { name: "NVDA · NVIDIA Corporation · NASDAQ" });
    await userEvent.click(option);
    expect(within(form).getByLabelText("Name")).toHaveValue("NVIDIA Corporation");
    expect(within(form).getByLabelText("Security symbol")).toHaveValue("NVDA");
    expect(within(form).getByLabelText("Country / region")).toHaveValue("US");
    expect(within(form).getByLabelText("Trading market")).toHaveValue("NASDAQ");
    expect(within(form).getByLabelText("Currency")).toHaveValue("USD");
    expect(within(form).getByLabelText("Quote source")).toHaveValue("provider");
    expect(within(form).getByLabelText("Quote lookup symbol")).toHaveValue("NVDA");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
    expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({
      name: "NVIDIA Corporation",
      type: "stock",
      symbol: "NVDA",
      marketCode: "NASDAQ",
      countryCode: "US",
      quoteCurrency: "USD",
      quoteSource: "provider",
      providerKey: "yahoo_finance",
      providerSymbol: "NVDA",
    }));
  });

  it("fills NYSE Arca from a Yahoo ETF search result", async () => {
    searchInstruments.mockResolvedValue([{
      providerKey: "yahoo_finance",
      providerSymbol: "SPY",
      name: "SPDR S&P 500 ETF Trust",
      symbol: "SPY",
      type: "etf",
      marketCode: "ARCA",
      countryCode: "US",
      quoteCurrency: "USD",
      exchange: "NYSEArca",
    }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.selectOptions(within(form).getByLabelText("Type"), "etf");
    await userEvent.type(within(form).getByLabelText("Search Yahoo"), "SPY");
    await waitFor(() => expect(searchInstruments).toHaveBeenLastCalledWith("SPY", "etf"));
    await userEvent.click(await within(form).findByRole("option", { name: "SPY · SPDR S&P 500 ETF Trust · NYSEArca" }));
    expect(within(form).getByLabelText("Trading market")).toHaveValue("ARCA");
    expect(within(form).getByLabelText("Country / region")).toHaveValue("US");
    expect(selectValues(within(form).getByLabelText("Trading market"))).toEqual(["", "NASDAQ", "NYSE", "AMEX", "ARCA", "BZX", "EDGX", "IEX"]);
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
    expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({
      name: "SPDR S&P 500 ETF Trust",
      type: "etf",
      symbol: "SPY",
      marketCode: "ARCA",
      countryCode: "US",
      quoteCurrency: "USD",
      quoteSource: "provider",
      providerKey: "yahoo_finance",
      providerSymbol: "SPY",
    }));
  });

  it("fills Cboe BZX from a Yahoo ETF search result", async () => {
    searchInstruments.mockResolvedValue([{
      providerKey: "yahoo_finance",
      providerSymbol: "ARKK",
      name: "ARK Innovation ETF",
      symbol: "ARKK",
      type: "etf",
      marketCode: "BZX",
      countryCode: "US",
      quoteCurrency: "USD",
      exchange: "Cboe BZX",
    }]);
    renderManagement();
    await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
    const form = await screen.findByRole("form", { name: "Instrument form" });
    await userEvent.selectOptions(within(form).getByLabelText("Type"), "etf");
    await userEvent.type(within(form).getByLabelText("Search Yahoo"), "ARKK");
    await waitFor(() => expect(searchInstruments).toHaveBeenLastCalledWith("ARKK", "etf"));
    await userEvent.click(await within(form).findByRole("option", { name: "ARKK · ARK Innovation ETF · Cboe BZX" }));
    expect(within(form).getByLabelText("Trading market")).toHaveValue("BZX");
    expect(within(form).getByLabelText("Country / region")).toHaveValue("US");
    await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
    expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({
      name: "ARK Innovation ETF",
      type: "etf",
      symbol: "ARKK",
      marketCode: "BZX",
      countryCode: "US",
      quoteSource: "provider",
      providerKey: "yahoo_finance",
      providerSymbol: "ARKK",
    }));
  });
});


describe("optional instrument short name", () => {
  it.each(["en"])("edits and clears by keyboard in %s", async (language) => {
    await i18n.changeLanguage(language);
    const t = i18n.t.bind(i18n);
    const original = { id: "i1", name: "Full identity name", shortName: "家庭 🌿", symbol: "000001", isin: "CN000001", type: "mutual_fund", quoteCurrency: "USD", quoteSource: "manual", providerKey: "eastmoney", providerSymbol: "000001" };
    listInstruments.mockResolvedValue([original]);
    updateInstrument.mockImplementationOnce(async (_id, request) => {
      const saved = { ...original, shortName: request.shortName };
      listInstruments.mockResolvedValue([saved]);
      return saved;
    });
    renderManagement();
    expect(await screen.findByText("家庭 🌿")).toBeInTheDocument();
    expect(screen.getByText(original.name)).toHaveClass("text-xs", "text-muted-foreground");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: t("investmentAssets.editInstrument", { name: "家庭 🌿 · 000001" }) }));
    const field = screen.getByLabelText(t("portfolio.shortName"));
    expect(field).toHaveValue("家庭 🌿");
    field.focus();
    await user.keyboard("{Control>}a{/Control}{Backspace}  New alias 🌿  ");
    await user.click(screen.getByRole("button", { name: t("common.save") }));
    await waitFor(() => expect(updateInstrument).toHaveBeenCalledWith("i1", expect.objectContaining({ shortName: "New alias 🌿", symbol: original.symbol, isin: original.isin, providerKey: original.providerKey, providerSymbol: original.providerSymbol })));
    // Reopen the editor from refreshed saved data, then clear explicitly.
    await waitFor(() => expect(screen.queryByRole("form", { name: t("portfolio.instrumentFormLabel") })).not.toBeInTheDocument());
    await user.click(await screen.findByRole("button", { name: t("investmentAssets.editInstrument", { name: "New alias 🌿 · 000001" }) }));
    await user.clear(screen.getByLabelText(t("portfolio.shortName")));
    await user.click(screen.getByRole("button", { name: t("common.save") }));
    await waitFor(() => expect(updateInstrument).toHaveBeenLastCalledWith("i1", expect.objectContaining({ shortName: "" })));
  });

  it("searches duplicate aliases and preserves both share classes", async () => {
    listInstruments.mockResolvedValue([
      { id: "i1", shortName: "Family", name: "Fund A", symbol: "000001", type: "mutual_fund", quoteCurrency: "CNY", quoteSource: "manual" },
      { id: "i2", shortName: "Family", name: "Fund B", symbol: "000002", type: "mutual_fund", quoteCurrency: "CNY", quoteSource: "manual" },
    ]);
    renderManagement(true);
    expect(await screen.findAllByText("Family")).toHaveLength(2);
    await userEvent.type(screen.getByLabelText(i18n.t("marketData.searchInstruments")), "Family");
    expect(screen.getByText("Fund A")).toBeInTheDocument();
    expect(screen.getByText("Fund B")).toBeInTheDocument();
  });
});

it("validates short names by Unicode code points and keeps an invalid form editable", async () => {
  renderManagement();
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Add instrument" }));
  const form = screen.getByRole("form", { name: "Instrument form" });
  await user.type(within(form).getByLabelText("Name"), "Full identity");
  const alias = within(form).getByLabelText("Short name (optional)");
  await user.type(alias, "🌿".repeat(121));
  await user.click(within(form).getByRole("button", { name: "Add instrument" }));
  expect(await within(form).findByRole("alert")).toHaveTextContent("Use at most 120 characters.");
  expect(createInstrument).not.toHaveBeenCalled();
  await user.clear(alias);
  await user.type(alias, "🌿".repeat(120));
  await user.click(within(form).getByRole("button", { name: "Add instrument" }));
  await waitFor(() => expect(createInstrument).toHaveBeenCalledWith(expect.objectContaining({ shortName: "🌿".repeat(120) })));
});

it("excludes every product-owned instrument but retains an ordinary manual bank investment", async () => {
  listInstruments.mockResolvedValue([
    {id:"ordinary",name:"Ordinary NAV",type:"bank_investment_product",quoteSource:"manual",quoteCurrency:"USD"},
    ...["open","settled","cancelled"].map(state=>({id:state,name:`Managed ${state}`,type:"bank_investment_product",quoteSource:"manual",quoteCurrency:"USD",managedProductId:`product-${state}`})),
  ]);
  renderManagement();
  expect(await screen.findByText("Ordinary NAV")).toBeInTheDocument();
  expect(screen.queryByText(/Managed /)).not.toBeInTheDocument();
});
it("fails closed when the enriched ownership inventory cannot be loaded", async () => {
  listInstruments.mockRejectedValue(new Error("ownership unavailable"));renderManagement();
  expect(await screen.findByRole("button",{name:"Try again"}, { timeout: 3000 })).toBeInTheDocument();
  expect(screen.queryByRole("button",{name:"Edit"})).not.toBeInTheDocument();
});

it("preserves drafts across editor tabs and supports keyboard switching", async () => {
  listInstruments.mockResolvedValue([{ id: "draft", name: "Synthetic draft", type: "stock", quoteCurrency: "USD", quoteSource: "manual" }]);
  const user = userEvent.setup();
  renderManagement();
  await user.click(await screen.findByRole("button", { name: /^Edit / }));
  await user.type(screen.getByLabelText("Name"), " revised");
  const details = screen.getByRole("tab", { name: "Instrument details" });
  details.focus();
  await user.keyboard("{ArrowRight}{Enter}");
  expect(screen.getByRole("tab", { name: "Set price" })).toHaveAttribute("aria-selected", "true");
  const pricePanel = screen.getByRole("tabpanel", { name: "Set price" });
  await user.type(within(pricePanel).getByLabelText("Unit price (USD)"), "12.3456");
  await user.click(screen.getByRole("tab", { name: "Set closed day" }));
  expect(screen.getByRole("tabpanel", { name: "Set closed day" })).toBeVisible();
  expect(screen.queryByRole("button", { name: "Set price" })).not.toBeInTheDocument();
  await user.click(details);
  expect(screen.getByLabelText("Name")).toHaveValue("Synthetic draft revised");
  await user.click(screen.getByRole("tab", { name: "Set price" }));
  expect(within(screen.getByRole("tabpanel", { name: "Set price" })).getByLabelText("Unit price (USD)")).toHaveValue("12.3456");
  expect(updateInstrument).not.toHaveBeenCalled();
  expect(appendManualQuote).not.toHaveBeenCalled();
  expect(setClosedDate).not.toHaveBeenCalled();
});
it("opens the price tab for a dated repair and hides manual entry for Agent instruments", async () => {
  listInstruments.mockResolvedValue([{ id: "repair", name: "Repair fund", type: "mutual_fund", quoteCurrency: "USD", quoteSource: "manual" }]);
  const view = renderManagement(true, { instrumentId: "repair", action: "manual_entry", rangeStart: "2026-01-02" });
  expect(await screen.findByRole("tab", { name: "Set price" })).toHaveAttribute("aria-selected", "true");
  expect(screen.getByRole("tabpanel", { name: "Set price" })).toBeVisible();
  view.unmount();
  listInstruments.mockResolvedValue([{ id: "agent", name: "Agent fund", type: "mutual_fund", quoteCurrency: "USD", quoteSource: "agent" }]);
  renderManagement(true, { instrumentId: "agent", action: "manual_entry" });
  expect(await screen.findByRole("tab", { name: "Instrument details" })).toHaveAttribute("aria-selected", "true");
  expect(screen.queryByRole("tab", { name: "Set price" })).not.toBeInTheDocument();
});

it("links an empty instrument name error and clears its state after correction", async () => {
  renderManagement();
  await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
  const form = screen.getByRole("form", { name: "Instrument form" });
  const name = within(form).getByLabelText("Name");
  expect(name).toHaveAttribute("aria-invalid", "false");
  await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
  await waitFor(() => expect(name).toHaveFocus());
  expect(name).toHaveAttribute("aria-invalid", "true");
  expect(name).toHaveAccessibleDescription("Must not be empty");
  expect(createInstrument).not.toHaveBeenCalled();
  await userEvent.type(name, "Synthetic instrument");
  await waitFor(() => expect(name).toHaveAttribute("aria-invalid", "false"));
  expect(name).not.toHaveAttribute("aria-describedby");
});

it("associates a server provider-symbol error and clears it for a corrected retry", async () => {
  createInstrument.mockRejectedValueOnce(new Error(JSON.stringify({ code: "validation", field: "providerSymbol", message: "invalid" }))).mockResolvedValue({ id: "new" });
  renderManagement();
  await userEvent.click(await screen.findByRole("button", { name: "Add instrument" }));
  const form = screen.getByRole("form", { name: "Instrument form" });
  await userEvent.type(within(form).getByLabelText("Name"), "Synthetic stock");
  const symbol = form.querySelector<HTMLInputElement>("#instrument-provider-symbol")!;
  await userEvent.type(symbol, "UNKNOWN");
  await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
  const error = await within(form).findByRole("alert");
  await waitFor(() => expect(symbol).toHaveFocus());
  expect(symbol).toHaveAttribute("aria-invalid", "true");
  expect(symbol).toHaveAttribute("aria-describedby", error.id);
  await userEvent.clear(symbol);
  await userEvent.type(symbol, "NVDA");
  expect(within(form).queryByRole("alert")).not.toBeInTheDocument();
  await userEvent.click(within(form).getByRole("button", { name: "Add instrument" }));
  await waitFor(() => expect(createInstrument).toHaveBeenCalledTimes(2));
});

it("names each edit action after its instrument and opens the selected editor", async () => {
  listInstruments.mockResolvedValue([
    { id: "synthetic-alpha", name: "Synthetic Alpha", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
    { id: "synthetic-beta", name: "Synthetic Beta", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
  ]);
  renderManagement();
  expect(await screen.findByRole("button", { name: "Edit Synthetic Alpha" })).toHaveTextContent("Edit");
  const editBeta = screen.getByRole("button", { name: "Edit Synthetic Beta" });
  expect(editBeta).toHaveTextContent("Edit");
  await userEvent.click(editBeta);
  expect(screen.getByLabelText("Name")).toHaveValue("Synthetic Beta");
});

it("distinguishes same-name edit actions by their instrument identities", async () => {
  listInstruments.mockResolvedValue([
    { id: "alpha", name: "Synthetic Fund", symbol: "ALPHA", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
    { id: "beta", name: "Synthetic Fund", symbol: "BETA", type: "etf", quoteCurrency: "CAD", quoteSource: "manual" },
  ]);
  renderManagement();
  expect(await screen.findByRole("button", { name: "Edit ALPHA" })).toHaveTextContent("Edit");
  await userEvent.click(screen.getByRole("button", { name: "Edit BETA" }));
  expect(screen.getByLabelText("Name")).toHaveValue("Synthetic Fund");
  expect(screen.getByLabelText("Currency")).toHaveValue("CAD");
});

it("confines a failed save to the editor that submitted it", async () => {
  listInstruments.mockResolvedValue([
    { id: "alpha", name: "Synthetic Alpha", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
    { id: "beta", name: "Synthetic Beta", type: "etf", quoteCurrency: "USD", quoteSource: "manual" },
  ]);
  updateInstrument.mockRejectedValueOnce(new Error(JSON.stringify({ code: "validation", field: "name", maxLength: 120, message: "too long" })));
  const user = userEvent.setup();
  renderManagement();
  await user.click(await screen.findByRole("button", { name: "Edit Synthetic Alpha" }));
  const alphaName = screen.getByRole("textbox", { name: "Name" });
  fireEvent.change(alphaName, { target: { value: "界".repeat(121) } });
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(alphaName).toHaveAccessibleDescription(/Use 120 characters or fewer/));
  expect(alphaName).toHaveFocus();
  await user.keyboard("{Escape}");

  for (const name of ["Synthetic Beta", "Synthetic Alpha"]) {
    await waitFor(() => expect(screen.queryByRole("form", { name: "Instrument form" })).not.toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: `Edit ${name}` }));
    const form = screen.getByRole("form", { name: "Instrument form" });
    const field = within(form).getByRole("textbox", { name: "Name" });
    expect(field).toHaveValue(name);
    expect(field).toHaveAttribute("aria-invalid", "false");
    expect(within(form).queryByRole("alert")).not.toBeInTheDocument();
    await user.keyboard("{Escape}");
  }
  expect(updateInstrument).toHaveBeenCalledTimes(1);
});

it("keeps a reopened instrument from saving twice while its previous save is pending", async () => {
  const instrument = { id: "alpha", name: "Synthetic Alpha", type: "etf", quoteCurrency: "USD", quoteSource: "manual" };
  listInstruments.mockResolvedValue([instrument]);
  let finishSave!: (value: typeof instrument) => void;
  updateInstrument.mockReturnValueOnce(new Promise(resolve => { finishSave = resolve; }));
  const user = userEvent.setup();
  renderManagement();
  const edit = await screen.findByRole("button", { name: "Edit Synthetic Alpha" });
  await user.click(edit);
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(updateInstrument).toHaveBeenCalledTimes(1));
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("form", { name: "Instrument form" })).not.toBeInTheDocument());

  await user.click(edit);
  const form = screen.getByRole("form", { name: "Instrument form" });
  expect(within(form).getByRole("button", { name: i18n.t("common.pending") })).toBeDisabled();
  await act(async () => finishSave(instrument));
  expect(await within(form).findByRole("button", { name: "Save" })).toBeEnabled();
  expect(form).toBeInTheDocument();
  expect(updateInstrument).toHaveBeenCalledTimes(1);
});

it("waits for a list retry, stays retryable after failure, and recovers on the next attempt", async () => {
  let rejectRetry!: (error: Error) => void;
  const pendingRetry = new Promise<never>((_, reject) => { rejectRetry = reject; });
  listInstruments.mockRejectedValueOnce(new Error("failed"))
    .mockReturnValueOnce(pendingRetry)
    .mockResolvedValue([{ id: "synthetic-recovered", name: "Recovered fund", type: "etf", quoteCurrency: "USD", quoteSource: "manual" }]);
  render(<QueryClientProvider client={createTestQueryClient({ retry: false })}><InstrumentManagement pageId="market-data" active /></QueryClientProvider>);
  const retry = await screen.findByRole("button", { name: "Try again" });
  await userEvent.click(retry);
  expect(await screen.findByRole("button", { name: "Loading" })).toBe(retry);
  expect(retry).toHaveFocus();
  fireEvent.click(retry);
  expect(listInstruments).toHaveBeenCalledTimes(2);
  await act(async () => rejectRetry(new Error("failed again")));
  const nextRetry = await screen.findByRole("button", { name: "Try again" });
  expect(nextRetry).toBe(retry);
  expect(nextRetry).toHaveFocus();
  await userEvent.keyboard("{Enter}");
  expect(await screen.findByRole("button", { name: "Edit Recovered fund" })).toBeVisible();
  expect(listInstruments).toHaveBeenCalledTimes(3);
});
