import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test/queryClient";
import type { HealthFocus } from "@/app/navigation";
import { NavigationContext, type ObjectNavigation } from "@/app/NavigationContext";
import { DataHealthPage, focusedHealthIssues } from "./DataHealthPage";
import type { HealthIssueDTO } from "../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/marketdata/models";
import i18n from "@/i18n";

const scanHealth = vi.fn();
const previewSync = vi.fn();
const startSync = vi.fn();
const getCurrentSyncJob = vi.fn(async (): Promise<Record<string, unknown> & { jobId: string }> => ({ jobId: "" }));
const refreshAll = vi.fn();
const listAccounts = vi.fn();

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: () => () => undefined,
  },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/marketdata", () => ({
  Service: {
    ScanMarketDataHealth: () => scanHealth(),
    GetCurrentSyncJob: () => getCurrentSyncJob(),
    ReviewMarketDataSync: (request: unknown) => previewSync(request),
    ConfirmMarketDataSync: (request: unknown, reviewId: string) => startSync(request, reviewId),
    StartMarketDataSync: (request: unknown) => startSync(request),
    CancelSyncJob: vi.fn(),
    StartRefreshAll: (...args: unknown[]) => refreshAll(...args),
    StartRefreshMissingOrStale: (...args: unknown[]) => refreshAll(...args),
  },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/settings", () => ({
  Service: { Load: () => Promise.resolve({ timezone: "Asia/Singapore" }) },
}));

vi.mock("../../../bindings/github.com/waltwang/nestworth-go/internal/wailsapi/account", () => ({
  Service: { ListAccounts: (filter: unknown) => listAccounts(filter) },
}));

function renderPage(props: { focus?: HealthFocus; onOpenSettings?: () => void; onOpenMarketData?: () => void } = {}, navigation: ObjectNavigation | null = null) {
  const queryClient = createTestQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <NavigationContext.Provider value={navigation}><DataHealthPage {...props} /></NavigationContext.Provider>
    </QueryClientProvider>,
  );
}

describe("DataHealthPage", () => {
  beforeEach(() => {
    scanHealth.mockReset();
    previewSync.mockReset();
    startSync.mockReset();
    getCurrentSyncJob.mockReset();
    refreshAll.mockReset();
    listAccounts.mockReset();
    listAccounts.mockResolvedValue([{ account: { id: "broker", name: "Family brokerage" } }, { account: { id: "archived", name: "Previous bank", archivedAt: "2026-09-21T00:00:00Z" } }]);
    getCurrentSyncJob.mockResolvedValue({ jobId: "" });
    previewSync.mockResolvedValue({
      reviewId: "review-1",
      estimatedRequestCount: 4,
      instrumentTargets: 1,
      fxTargets: 1,
      latestInstrumentCount: 1,
      latestFxCount: 1,
      snapshotWorkEstimate: 2,
      unresolved: [{ targetKey: "provider:coingecko", code: "missing_key", reason: "missing" }],
    });
    startSync.mockResolvedValue({ job: { jobId: "job-1", outcome: "running", phase: "plan", completedTargets: 0, targetCount: 1 }, attached: false, conflict: false });
  });

  it("shows pending daily references for the focused date without offering premature repair", async () => {
    scanHealth.mockResolvedValue({ healthy:false, incompleteSince:"2026-09-21", coverageThrough:"2026-09-21", lastFinalizedMarketDate:"2026-09-21", issueCount:1, executableCount:0, prerequisiteCount:0, snapshotDays:0,
      issues:[{id:"pending-gold",kind:"history_pending",severity:"warning",targetKey:"instrument:gold",instrumentId:"gold",label:"Gold",provider:"yahoo_finance",rangeStart:"2026-09-21",rangeEnd:"2026-09-21",action:"none",executable:false,reason:"daily_reference_pending",nextCheckAt:"2026-09-22T12:00:00+08:00"}] });
    renderPage({focus:{rangeStart:"2026-09-21",rangeEnd:"2026-09-21"}});
    expect(await screen.findByText("Waiting for daily reference")).toBeInTheDocument();
    expect(screen.getByText(/Daily reference is not yet finalized/)).toBeInTheDocument();
    expect(screen.getByText(/2026-09-22 12:00:00\+08:00/)).toBeInTheDocument();
    expect(screen.queryByText("All data is healthy")).not.toBeInTheDocument();
    expect(screen.getByTestId("repair-all")).toBeDisabled();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
  });

  it("explains Agent quote gaps without offering manual entry or provider repair", async () => {
    scanHealth.mockResolvedValue({
      healthy: false, issueCount: 1, executableCount: 0, prerequisiteCount: 1, snapshotDays: 0,
      issues: [{ id: "agent-1", kind: "missing_agent_price", severity: "blocking", targetKey: "instrument:i1", instrumentId: "i1", label: "Private Fund", action: "none", executable: false, reason: "agent_data_required" }],
    });
    renderPage();
    const issue = await screen.findByTestId("health-issue-missing_agent_price");
    expect(issue).toHaveTextContent("Ask your Agent to supply this quote through MCP.");
    expect(within(issue).queryByRole("button", { name: "Add manual data" })).not.toBeInTheDocument();
    expect(screen.getByTestId("repair-all")).toBeDisabled();
  });

  it.each([
    ["en", "Holding amount exceeds the supported range. Check the quantity and price."],
    ["zh-CN", "持仓金额超出支持范围，请检查数量和价格。"],
    ["zh-TW", "持倉金額超出支援範圍，請檢查數量和價格。"],
  ])("explains holding overflow with distinct accounts and actions in %s", async (language, reason) => {
    await i18n.changeLanguage(language);
    const issues = ["broker", "archived"].map(accountId => ({
      id: `overflow-${accountId}`, kind: "incomplete_valuation", severity: "blocking", groupKey: "instrument:i1",
      targetKey: "instrument:i1", instrumentId: "i1", accountId, label: "Equity fund", code: "holding_amount",
      reason: "holding_amount_out_of_range", action: "instrument_editor", executable: false,
    }));
    scanHealth.mockResolvedValue({ healthy: false, issueCount: 2, executableCount: 0, prerequisiteCount: 2, snapshotDays: 0, issues });
    const navigation = { open: vi.fn(), openHealth: vi.fn() };
    renderPage({}, navigation);
    await screen.findByText("Family brokerage · Equity fund");
    expect(screen.getByText("Previous bank · Equity fund")).toBeInTheDocument();
    const rows = screen.getAllByTestId("health-issue-incomplete_valuation");
    for (const row of rows) {
      expect(row).toHaveTextContent(reason);
      expect(row).not.toHaveTextContent(i18n.t("common.unknownValue"));
      expect(row).toHaveTextContent(i18n.t("dataHealth.action.instrument_editor"));
      expect(within(row).getByRole("button", { name: i18n.t("dataHealth.openInstrument") })).toBeEnabled();
    }
    expect(screen.getByTestId("repair-all")).toBeDisabled();
    await userEvent.click(within(rows[0]).getByRole("button", { name: i18n.t("connections.viewGap") }));
    expect(navigation.openHealth).toHaveBeenLastCalledWith(expect.objectContaining({
      accountId: "broker", instrumentId: "i1", label: "Family brokerage · Equity fund",
      reason: "holding_amount_out_of_range", action: "instrument_editor", executable: false,
    }));
    await userEvent.click(within(rows[1]).getByRole("button", { name: i18n.t("dataHealth.openInstrument") }));
    expect(navigation.openHealth).toHaveBeenLastCalledWith({ ...issues[1], label: "Previous bank · Equity fund" });
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
    expect(refreshAll).not.toHaveBeenCalled();
  });

  it("opens the history recalculation section from a repairable snapshot", async () => {
    scanHealth.mockResolvedValue({
      healthy: false, issueCount: 1, executableCount: 1, prerequisiteCount: 0, snapshotDays: 1,
      issues: [{
        id: "snapshot", kind: "snapshot_missing", severity: "blocking", action: "repair",
        rangeStart: "2026-09-20", rangeEnd: "2026-09-20", executable: true,
      }],
    });
    const open = vi.fn();
    renderPage({}, { open, openHealth: vi.fn() });
    await userEvent.click(await screen.findByRole("button", { name: "Open history recalculation" }));
    expect(open).toHaveBeenCalledWith({ page: "settings", section: "data", focus: "history-rebuild" });
    expect(startSync).not.toHaveBeenCalled();
  });

  it("keeps pending coverage distinct from an unavailable holding amount", async () => {
    scanHealth.mockResolvedValue({
      healthy: false, issueCount: 1, executableCount: 0, prerequisiteCount: 0, snapshotDays: 0,
      issues: [{ id: "pending", kind: "valuation_provisional", severity: "info", targetKey: "instrument:i1", label: "Equity fund",
        code: "valuation_coverage_pending", reason: "valuation_coverage_pending", action: "none", executable: false }],
    });
    renderPage();
    const row = await screen.findByTestId("health-issue-valuation_provisional");
    expect(row).toHaveTextContent(i18n.t("valuation.returnPending"));
    expect(row).toHaveTextContent(i18n.t("valuation.awaitingUpdate"));
    expect(row).not.toHaveTextContent(i18n.t("common.unknownValue"));
    expect(screen.getByText(i18n.t("dataHealth.kind.valuation_provisional"))).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("common.unknownValue"))).not.toBeInTheDocument();
    expect(screen.getByTestId("repair-all")).toBeDisabled();
  });

  it("opens with a local scan and does not start provider work", async () => {
    scanHealth.mockResolvedValue({
      healthy: true,
      coverageThrough: "2026-09-09",
      lastFinalizedMarketDate: "2026-09-09",
      issueCount: 0,
      executableCount: 0,
      prerequisiteCount: 0,
      snapshotDays: 0,
      issues: [],
    });
    renderPage();
    expect(await screen.findByTestId("data-health-page")).toBeInTheDocument();
    expect(await screen.findByText("All data is healthy")).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("dataHealth.pendingCoverageTitle"))).not.toBeInTheDocument();
    expect(screen.getByTestId("data-health-coverage").querySelector(".text-success")).not.toBeNull();
    expect(scanHealth).toHaveBeenCalled();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
    expect(refreshAll).not.toHaveBeenCalled();
  });

  it("keeps executable repairs and manual prerequisites separate", async () => {
    const onOpenSettings = vi.fn();
    const onOpenMarketData = vi.fn();
    scanHealth.mockResolvedValue({
      healthy: false,
      incompleteSince: "2026-09-05",
      issueCount: 3,
      executableCount: 1,
      prerequisiteCount: 2,
      snapshotDays: 0,
      issues: [
        {
          id: "hist",
          kind: "missing_instrument_history",
          severity: "blocking",
          groupKey: "instrument:i1",
          targetKey: "instrument:i1",
          label: "AAPL",
          provider: "coingecko",
          instrumentId: "i1",
          rangeStart: "2026-09-02",
          rangeEnd: "2026-09-04",
          action: "repair",
          executable: true,
        },
        {
          id: "key",
          kind: "missing_provider_key",
          severity: "blocking",
          groupKey: "provider_key:coingecko",
          targetKey: "provider:coingecko",
          label: "coingecko",
          provider: "coingecko",
          action: "provider_settings",
          executable: false,
        },
        {
          id: "manual",
          kind: "missing_manual_price",
          severity: "blocking",
          groupKey: "instrument:m1",
          targetKey: "instrument:m1",
          label: "ABC Bank Wealth",
          instrumentId: "m1",
          rangeStart: "2026-09-06",
          action: "manual_entry",
          executable: false,
        },
      ],
    });
    renderPage({ onOpenSettings, onOpenMarketData });
    expect(await screen.findByText("Data incomplete since 2026-09-05")).toBeInTheDocument();
    expect(screen.getByText("Executable repairs")).toBeInTheDocument();
    expect(screen.getByText("Prerequisites")).toBeInTheDocument();
    expect(screen.getByText("AAPL")).toBeInTheDocument();
    expect(screen.getByText("ABC Bank Wealth")).toBeInTheDocument();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole("button", { name: "Open provider settings" }));
    expect(onOpenSettings).toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Add manual data" }));
    expect(await screen.findByRole("dialog", { name: "Set price" })).toBeInTheDocument();
    expect(onOpenMarketData).not.toHaveBeenCalled();
  });

  it("shows a repair preview before starting Repair All", async () => {
    scanHealth.mockResolvedValue({
      healthy: false,
      incompleteSince: "2026-09-05",
      issueCount: 1,
      executableCount: 1,
      prerequisiteCount: 0,
      snapshotDays: 2,
      issues: [
        {
          id: "hist",
          kind: "missing_instrument_history",
          severity: "blocking",
          groupKey: "instrument:i1",
          targetKey: "instrument:i1",
          label: "AAPL",
          action: "repair",
          executable: true,
        },
      ],
    });
    renderPage();
    const trigger = await screen.findByTestId("repair-all");
    // WebKit button clicks can invoke the action without moving DOM focus.
    fireEvent.click(trigger);
    expect(await screen.findByTestId("repair-preview")).toBeInTheDocument();
    expect(startSync).not.toHaveBeenCalled();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(trigger).toHaveFocus());
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(startSync).not.toHaveBeenCalled();

    await userEvent.keyboard("{Enter}");
    expect(await screen.findByTestId("repair-preview")).toBeInTheDocument();
    await userEvent.click(screen.getByTestId("confirm-repair"));
    await waitFor(() => expect(startSync).toHaveBeenCalledWith({ scope: "repair_all" }, "review-1"));
  });

  it("renders repairable Yahoo gaps without Cannot automatically repair", async () => {
    scanHealth.mockResolvedValue({
      healthy: false,
      incompleteSince: "2026-09-02",
      issueCount: 2,
      executableCount: 1,
      prerequisiteCount: 0,
      snapshotDays: 0,
      issues: [
        {
          id: "yahoo-msft",
          kind: "missing_instrument_history",
          severity: "blocking",
          groupKey: "instrument:i2",
          targetKey: "instrument:i2",
          label: "Microsoft",
          provider: "yahoo_finance",
          instrumentId: "i2",
          rangeStart: "2026-09-02",
          rangeEnd: "2026-09-04",
          action: "repair",
          executable: true,
        },
        {
          id: "gold",
          kind: "unsupported_coverage",
          severity: "warning",
          groupKey: "instrument:g1",
          targetKey: "instrument:g1",
          label: "Gold",
          provider: "yahoo_finance",
          instrumentId: "g1",
          action: "none",
          reason: "instrument_type_unsupported",
          executable: false,
        },
      ],
    });
    renderPage();
    expect(await screen.findByText("Microsoft")).toBeInTheDocument();
    expect(screen.getByText("Executable repairs")).toBeInTheDocument();
    expect(screen.getAllByText(/yahoo_finance/).length).toBeGreaterThan(0);
    const microsoftRow = screen.getByText("Microsoft").closest("li");
    expect(microsoftRow).not.toHaveTextContent("Not auto-repairable");
    expect(microsoftRow).toHaveTextContent("Included in Repair All");
    const goldRow = screen.getByText("Gold").closest("li");
    expect(goldRow).toHaveTextContent("Not auto-repairable");
    expect(goldRow).toHaveTextContent("This instrument type is not supported for automatic history");
  });

  it("disables Repair All when only prerequisites remain", async () => {
    scanHealth.mockResolvedValue({
      healthy: false,
      incompleteSince: "2026-09-05",
      issueCount: 2,
      executableCount: 0,
      prerequisiteCount: 2,
      snapshotDays: 0,
      issues: [
        {
          id: "key",
          kind: "missing_provider_key",
          severity: "blocking",
          groupKey: "provider_key:coingecko",
          targetKey: "provider:coingecko",
          label: "coingecko",
          provider: "coingecko",
          action: "provider_settings",
          executable: false,
        },
        {
          id: "manual",
          kind: "missing_manual_price",
          severity: "blocking",
          groupKey: "instrument:m1",
          targetKey: "instrument:m1",
          label: "ABC Bank Wealth",
          action: "manual_entry",
          executable: false,
        },
      ],
    });
    renderPage();
    const repair = await screen.findByTestId("repair-all");
    expect(repair).toBeDisabled();
    expect(previewSync).not.toHaveBeenCalled();
    expect(startSync).not.toHaveBeenCalled();
  });
});

 it("keeps a focused blocked snapshot visible with prerequisites outside its dates", async () => {
   scanHealth.mockResolvedValue({ healthy: false, issueCount: 1, issues: [
     { id: "snap", kind: "snapshot_outdated", severity: "blocking", targetKey: "snapshot", collapsed: true, executable: false, action: "repair", rangeStart: "2026-08-01", rangeEnd: "2026-09-01" },
     { id: "price", kind: "missing_manual_price", severity: "blocking", targetKey: "instrument:A", label: "Manual A", instrumentId: "A", collapsed: false, executable: false, action: "manual_entry", rangeStart: "2026-08-01", rangeEnd: "2026-08-02" },
   ] });
   renderPage({ focus: { rangeStart: "2026-09-01", rangeEnd: "2026-09-01" } });
   expect(await screen.findByTestId("health-issue-snapshot_outdated")).toBeInTheDocument();
   expect(await screen.findByText("Manual A")).toBeInTheDocument();
   expect(screen.queryByRole("button", { name: "Preview repair" })).not.toBeInTheDocument();
   expect(screen.getByTestId("repair-all")).toBeDisabled();
   expect(screen.getByText(/Repair all covers the entire household/)).toBeInTheDocument();
 });

describe("Snapshot issue context", () => {
  beforeEach(() => {
    listAccounts.mockResolvedValue([{ account: { id: "broker", name: "Family brokerage" } }, { account: { id: "archived", name: "Previous bank", archivedAt: "2026-09-21T00:00:00Z" } }]);
    getCurrentSyncJob.mockResolvedValue({ jobId: "" });
  });

  it("identifies account and currency, combines only matching adjacent dates, and preserves inspection scope", async () => {
    const issue = (id: string, accountId: string, currency: string, date: string, reason = "snapshot_incomplete") => ({
      id, kind: "snapshot_incomplete", severity: "warning", groupKey: "snapshot", targetKey: "snapshot", accountId,
      label: currency, rangeStart: date, rangeEnd: date, rangeCount: 1, reason, action: "none", executable: false,
    });
    const issues = [
      issue("usd-18", "broker", "USD", "2026-09-18"), issue("usd-19", "broker", "USD", "2026-09-19"), issue("usd-21", "broker", "USD", "2026-09-21"),
      issue("sgd-18", "broker", "SGD", "2026-09-18"), issue("sgd-19", "broker", "SGD", "2026-09-19"),
      issue("old-18", "archived", "USD", "2026-09-18"), issue("old-19", "archived", "USD", "2026-09-19"),
      issue("reason-18", "broker", "USD", "2026-09-18", "missing_current_input"),
    ];
    scanHealth.mockResolvedValue({ healthy: false, issueCount: 8, executableCount: 0, prerequisiteCount: 0, snapshotDays: 3, issues });
    const navigation = { open: vi.fn(), openHealth: vi.fn() };
    renderPage({}, navigation);
    const rows = await screen.findAllByTestId("health-issue-snapshot_incomplete");
    await waitFor(() => expect(rows).toHaveLength(5));
    expect(screen.getByText("8")).toBeInTheDocument();
    expect(screen.getByText("Family brokerage · SGD")).toBeInTheDocument();
    expect(screen.getByText("Previous bank · USD")).toBeInTheDocument();
    expect(screen.queryByText("snapshot", { exact: true })).not.toBeInTheDocument();
    const first = rows[0];
    expect(first).toHaveTextContent("Family brokerage · USD");
    expect(first).toHaveTextContent("2026-09-18 – 2026-09-19");
    expect(first).toHaveTextContent("2 affected days");
    await userEvent.click(within(first).getByRole("button", { name: "View gap" }));
    expect(navigation.open).toHaveBeenCalledWith({ page: "data-health", focus: expect.objectContaining({ accountId: "broker", rangeStart: "2026-09-18", rangeEnd: "2026-09-19", id: "", label: "Family brokerage · USD", snapshotComponentLabel: "USD" }) });
    expect(navigation.openHealth).not.toHaveBeenCalled();
    expect(listAccounts).toHaveBeenCalledWith(expect.objectContaining({ includeArchived: true }));
    expect(issues[0].rangeEnd).toBe("2026-09-18");
  });

  it("uses a translated name for household snapshot issues without an account", async () => {
    scanHealth.mockResolvedValue({ healthy: false, issueCount: 1, executableCount: 0, prerequisiteCount: 0, snapshotDays: 1, issues: [
      { id: "snapshot", kind: "snapshot_incomplete", severity: "warning", targetKey: "snapshot", groupKey: "snapshot", rangeStart: "2026-09-18", rangeEnd: "2026-09-18", action: "none", executable: false },
    ] });
    renderPage();
    expect(await screen.findByText("Household valuation snapshot")).toBeVisible();
    expect(screen.queryByText("snapshot", { exact: true })).not.toBeInTheDocument();
    expect(screen.getByTestId("repair-all")).toBeDisabled();
  });

  it("keeps a grouped cash focus on its currency and dates without including other assets", async () => {
    const issue = (id: string, label: string, date: string, instrumentId?: string): HealthIssueDTO => ({
      id, kind: "snapshot_incomplete", severity: "warning", groupKey: "snapshot", targetKey: "snapshot", accountId: "broker",
      label, instrumentId, rangeStart: date, rangeEnd: date, rangeCount: 1, action: "none", executable: false,
    });
    const issues = [
      issue("sgd-18", "SGD", "2026-09-18"), issue("sgd-19", "SGD", "2026-09-19"), issue("sgd-21", "SGD", "2026-09-21"),
      issue("usd-18", "USD", "2026-09-18"), issue("stock-18", "Equity fund", "2026-09-18", "fund"),
      issue("same-name-stock", "SGD", "2026-09-18", "other-fund"),
      { ...issue("other-kind", "SGD", "2026-09-18"), kind: "incomplete_valuation" },
      { ...issue("other-reason", "SGD", "2026-09-18"), reason: "missing_current_input" },
      { ...issue("other-account", "SGD", "2026-09-18"), accountId: "archived" },
    ];
    scanHealth.mockResolvedValue({ healthy: false, issueCount: issues.length, executableCount: 0, prerequisiteCount: 0, snapshotDays: 3, issues });
    const navigation = { open: vi.fn(), openHealth: vi.fn() };
    const page = renderPage({}, navigation);
    const rows = await screen.findAllByTestId("health-issue-snapshot_incomplete");
    const groupedRow = rows.find((row) => row.textContent?.includes("2 affected days"))!;
    await userEvent.click(within(groupedRow).getByRole("button", { name: "View gap" }));
    const focus = navigation.open.mock.calls[0][0].focus as HealthFocus;
    expect(focus.snapshotComponentLabel).toBe("SGD");
    expect(focus.label).toBe("Family brokerage · SGD");
    expect(focusedHealthIssues(issues, focus).map((item) => item.id)).toEqual(["sgd-18", "sgd-19"]);
    page.unmount();
    renderPage({ focus });
    const focusedRows = await screen.findAllByTestId("health-issue-snapshot_incomplete");
    expect(focusedRows).toHaveLength(1);
    expect(focusedRows[0]).toHaveTextContent("Family brokerage · SGD");
    expect(focusedRows[0]).toHaveTextContent("2026-09-18 – 2026-09-19");
    expect(screen.queryByText("Family brokerage · USD")).not.toBeInTheDocument();
    expect(screen.queryByText("Family brokerage · Equity fund")).not.toBeInTheDocument();
  });

  it("does not claim full health when counted gaps are zero but coverage is still pending", async () => {
    getCurrentSyncJob.mockResolvedValue({
      jobId: "job-done",
      outcome: "succeeded",
      items: [{
        targetKey: "instrument:sol", label: "Solana", symbol: "SOL", kind: "instrument", status: "fetched",
        provider: "coingecko", startDate: "2026-11-25", endDate: "2026-11-25", detail: "2026-11-25..2026-11-25",
      }],
    });
    scanHealth.mockResolvedValue({
      healthy: true, coverageThrough: "2026-11-25", lastFinalizedMarketDate: "2026-11-25",
      issueCount: 0, executableCount: 0, prerequisiteCount: 0, snapshotDays: 0,
      issues: [{
        id: "pending-sol", kind: "valuation_provisional", severity: "info", targetKey: "instrument:sol",
        instrumentId: "sol", label: "Solana", code: "valuation_coverage_pending", reason: "valuation_coverage_pending",
        action: "none", executable: false, rangeStart: "2026-11-25", rangeEnd: "2026-11-25",
      }],
    });
    renderPage();
    const coverage = await screen.findByTestId("data-health-coverage");
    const details = await screen.findByTestId("sync-work-details");
    expect(coverage).toHaveTextContent(i18n.t("dataHealth.pendingCoverageTitle"));
    expect(coverage).toHaveTextContent(i18n.t("dataHealth.pendingCoverageDescription"));
    expect(coverage).not.toHaveTextContent(i18n.t("dataHealth.healthyTitle"));
    expect(coverage).not.toHaveTextContent(i18n.t("syncReasons.unavailable"));
    expect(coverage.querySelector(".text-success")).toBeNull();
    expect(screen.getByText(i18n.t("dataHealth.kind.valuation_provisional"))).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("common.unknownValue"))).not.toBeInTheDocument();
    expect(details).toHaveTextContent("Solana");
    expect(details).toHaveTextContent("2026-11-25");
    expect(details).not.toHaveTextContent(i18n.t("syncReasons.unavailable"));
    expect(details).not.toHaveTextContent(i18n.t("dataHealth.pendingCoverageTitle"));
    expect(details).not.toHaveTextContent(i18n.t("dataHealth.healthyTitle"));
    expect(screen.queryByTestId("repair-all")).not.toBeInTheDocument();
  });

  it("keeps ledger-wide pending confirmation when the focused instrument hides that row", async () => {
    await i18n.changeLanguage("zh-CN");
    scanHealth.mockResolvedValue({
      healthy: true, coverageThrough: "2026-11-25", lastFinalizedMarketDate: "2026-11-25",
      issueCount: 0, executableCount: 0, prerequisiteCount: 0, snapshotDays: 0,
      issues: [{
        id: "pending-gold", kind: "valuation_provisional", severity: "info", targetKey: "instrument:gold",
        instrumentId: "gold", label: "黄金", code: "valuation_coverage_pending", reason: "valuation_coverage_pending",
        action: "none", executable: false, rangeStart: "2026-11-25", rangeEnd: "2026-11-25",
      }],
    });
    renderPage({ focus: { instrumentId: "btc", label: "Bitcoin" } });
    const coverage = await screen.findByTestId("data-health-coverage");
    expect(coverage).toHaveTextContent("可估值，部分历史数据待确认");
    expect(coverage).not.toHaveTextContent("数据全部健康");
    expect(screen.queryByText("黄金")).not.toBeInTheDocument();
    expect(screen.queryByTestId("health-issue-valuation_provisional")).not.toBeInTheDocument();
  });

  it("keeps an informational daily reference out of the all-clear summary", async () => {
    scanHealth.mockResolvedValue({
      healthy: true, issueCount: 0, executableCount: 0, prerequisiteCount: 0, snapshotDays: 0,
      issues: [{
        id: "pending-gold", kind: "history_pending", severity: "info", targetKey: "instrument:gold",
        label: "Gold", reason: "daily_reference_pending", code: "daily_reference_pending", action: "none", executable: false,
      }],
    });
    renderPage();
    expect(await screen.findByText(i18n.t("dataHealth.pendingCoverageTitle"))).toBeInTheDocument();
    expect(screen.getByText(i18n.t("dataHealth.kind.history_pending"))).toBeInTheDocument();
    expect(screen.queryByText(i18n.t("dataHealth.healthyTitle"))).not.toBeInTheDocument();
    expect(screen.queryByText(i18n.t("common.unknownValue"))).not.toBeInTheDocument();
  });

  it("keeps a real coverage gap prominent beside pending confirmation", async () => {
    scanHealth.mockResolvedValue({
      healthy: false, incompleteSince: "2026-11-20", issueCount: 1, executableCount: 1, prerequisiteCount: 0, snapshotDays: 0,
      issues: [
        {
          id: "gap", kind: "missing_instrument_history", severity: "blocking", targetKey: "instrument:btc",
          label: "Bitcoin", action: "repair", executable: true, rangeStart: "2026-11-20", rangeEnd: "2026-11-24",
        },
        {
          id: "pending", kind: "valuation_provisional", severity: "info", targetKey: "instrument:sol",
          label: "Solana", code: "valuation_coverage_pending", reason: "valuation_coverage_pending", action: "none", executable: false,
        },
      ],
    });
    renderPage();
    const coverage = await screen.findByTestId("data-health-coverage");
    expect(coverage).toHaveTextContent("Data incomplete since 2026-11-20");
    expect(coverage).toHaveTextContent("1 market-data gap");
    expect(coverage).not.toHaveTextContent(i18n.t("dataHealth.healthyTitle"));
    expect(coverage).not.toHaveTextContent(i18n.t("dataHealth.pendingCoverageTitle"));
    expect(screen.getByTestId("repair-all")).toBeEnabled();
    expect(screen.getByText(i18n.t("dataHealth.kind.valuation_provisional"))).toBeInTheDocument();
    expect(screen.getByText("Bitcoin")).toBeInTheDocument();
  });

  it("translates the pending coverage summary in every supported language", () => {
    expect(i18n.t("dataHealth.pendingCoverageTitle", { lng: "en" })).toBe("Valuation is available; some historical data is pending confirmation");
    expect(i18n.t("dataHealth.pendingCoverageDescription", { lng: "en" })).toBe("There are no counted coverage gaps. Some historical data is still awaiting confirmation, so returns are not final.");
    expect(i18n.t("dataHealth.kind.valuation_provisional", { lng: "en" })).toBe("Coverage pending confirmation");
    expect(i18n.t("dataHealth.pendingCoverageTitle", { lng: "zh-CN" })).toBe("可估值，部分历史数据待确认");
    expect(i18n.t("dataHealth.pendingCoverageDescription", { lng: "zh-CN" })).toBe("没有计入的覆盖缺口。部分历史数据仍待确认，收益尚未最终确定。");
    expect(i18n.t("dataHealth.kind.valuation_provisional", { lng: "zh-CN" })).toBe("待确认覆盖");
    expect(i18n.t("dataHealth.pendingCoverageTitle", { lng: "zh-TW" })).toBe("可估值，部分歷史資料待確認");
    expect(i18n.t("dataHealth.pendingCoverageDescription", { lng: "zh-TW" })).toBe("沒有計入的覆蓋缺口。部分歷史資料仍待確認，收益尚未最終確定。");
    expect(i18n.t("dataHealth.kind.valuation_provisional", { lng: "zh-TW" })).toBe("待確認覆蓋");
    expect(i18n.t("dataHealth.pendingCoverageTitle", { lng: "ja" })).toBe("評価額は算出できます。一部の過去データは確認待ちです");
    expect(i18n.t("dataHealth.pendingCoverageDescription", { lng: "ja" })).toBe("件数に入る不足はありません。一部の過去データはまだ確認待ちのため、リターンは確定していません。");
    expect(i18n.t("dataHealth.kind.valuation_provisional", { lng: "ja" })).toBe("確認待ちの対象範囲");
  });
});
