package desktop

import (
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/domain"
)

func marketSyncReason(reason, code string) i18n.MessageID {
	// Wrapper reasons identify the step. A known error code gives the cause.
	switch reason {
	case "latest_failed", "provider_error", "sync_failed":
		if detail := marketSyncReasonKey(code); detail != i18n.NoMessage {
			return detail
		}
	}
	if detail := marketSyncReasonKey(reason); detail != i18n.NoMessage {
		return detail
	}
	return marketSyncReasonKey(code)
}

func marketSyncReasonKey(key string) i18n.MessageID {
	switch key {
	case "missing_history", "history_pending":
		return i18n.MarketSyncNoHistoricalClose
	case "binding_missing":
		return i18n.HealthBinding
	case "coingecko_history_limit_365_days":
		return i18n.MarketSyncCoinGeckoLimit
	case "snapshot_incomplete":
		return i18n.MarketSyncSnapshotInputs
	case "snapshot_verification_failed":
		return i18n.MarketSyncSnapshotCheck
	case "rebuild_failed", string(domain.ErrHistoryUpdateFailed):
		return i18n.MarketSyncSnapshotRebuild
	case "workspace_fenced", string(domain.ErrBackupRestoreBusy):
		return i18n.MarketSyncWorkspaceUnavailable
	case "rate_limited", string(domain.ErrProviderRateLimit):
		return i18n.MarketWorkRateLimited
	case "authentication", string(domain.ErrProviderAuthentication):
		return i18n.MarketSyncProviderAuthentication
	case "transient_retries_exhausted", string(domain.ErrProviderUnavailable):
		return i18n.MarketSyncProviderUnavailable
	case "provider_error":
		return i18n.MarketSyncProviderError
	case "latest_failed":
		return i18n.MarketFailedLatest
	case "latest_plan_failed":
		return i18n.MarketSyncLatestPlanning
	case "sync_failed":
		return i18n.HealthRepairFailed
	case "persist_failed":
		return i18n.MarketSyncSaveFailed
	case "unsupported_price_basis", "unsupported_mapping", "refusing_fail_closed_history", "malformed_response",
		"malformed_close", "malformed_market_date", "provider_date_outside_requested_range", "duplicate_market_date",
		"provider_symbol_mismatch", "quote_currency_mismatch", "identity_pair_is_not_a_raw_observation",
		string(domain.ErrMalformedProviderResponse), string(domain.ErrMarketDataResponseTooLarge):
		return i18n.MarketSyncInvalidProviderData
	case string(domain.ErrUnsupportedProviderSymbol):
		return i18n.MarketSyncUnsupportedSymbol
	case "instrument_history_unsupported", "fx_history_unsupported", "history_capability_unavailable", "unsupported_currency_pair":
		return i18n.MarketSyncHistoryUnsupported
	case "market_not_supported_for_session_policy", "session_policy_unverified", "session_timezone_unknown":
		return i18n.MarketSyncSessionUnverified
	case "coingecko_crypto_only", "frankfurter_is_fx_only", "provider_not_selectable":
		return i18n.MarketSyncProviderUnsupported
	case "metal_fx_history_unavailable":
		return i18n.MarketSyncMetalFX
	case "fx_preferences", "fx_coverage", "agent_fx_coverage":
		return i18n.MarketSyncFXPlanning
	case "invalid_origin", string(domain.ErrMissingHistoryOrigin), string(domain.ErrHistoryTimezoneRequired):
		return i18n.HealthRepairHistoryRequired
	case "invalid_range":
		return i18n.MarketSyncInvalidRange
	default:
		return healthReason(key)
	}
}
