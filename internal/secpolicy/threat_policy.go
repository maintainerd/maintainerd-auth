package secpolicy

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// LoadThreatPolicy returns the effective threat-detection policy for a tenant,
// resolved from security_settings.threat_config with seeded defaults applied.
func LoadThreatPolicy(ctx context.Context, repo SecuritySettingRepository, tenantID int64) *security.ThreatConfig {
	cfg, _ := DefaultSecuritySettingConfig(settingKeyThreat)
	if repo != nil {
		if ss, err := repo.FindByTenantID(ctx, tenantID); err == nil && ss != nil {
			if merged, err := NormalizeSecuritySettingConfig(settingKeyThreat, jsonutil.JSONToMap(ss.ThreatConfig), nil); err == nil {
				cfg = merged
			}
		}
	}
	return &security.ThreatConfig{
		BruteForceDetectionEnabled:             jsonutil.Bool(cfg["brute_force_detection_enabled"]),
		ImpossibleTravelDetectionEnabled:       jsonutil.Bool(cfg["impossible_travel_detection_enabled"]),
		NewDeviceNotificationEnabled:           jsonutil.Bool(cfg["new_device_notification_enabled"]),
		VelocityCheckEnabled:                   jsonutil.Bool(cfg["velocity_check_enabled"]),
		RiskBasedStepUpEnabled:                 jsonutil.Bool(cfg["risk_based_step_up_enabled"]),
		CompromisedCredentialMonitoringEnabled: jsonutil.Bool(cfg["compromised_credential_monitoring_enabled"]),
		IPReputationCheckEnabled:               jsonutil.Bool(cfg["ip_reputation_check_enabled"]),
		BlockTorExitNodes:                      jsonutil.Bool(cfg["block_tor_exit_nodes"]),
		RiskStepUpThreshold:                    jsonutil.Int(cfg["risk_step_up_threshold"]),
		RiskBlockThreshold:                     jsonutil.Int(cfg["risk_block_threshold"]),
		VelocityFailuresPerIPPerHour:           jsonutil.Int(cfg["velocity_failures_per_ip_per_hour"]),
		DistinctAccountsPerIPPerHour:           jsonutil.Int(cfg["distinct_accounts_per_ip_per_hour"]),
	}
}
