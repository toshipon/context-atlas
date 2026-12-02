package largeproject

import (
	"fmt"
	"strconv"
)

func writeAzureEnvironment(files map[string]string, env environment, names []string) {
	dir := "azure/env/" + env.name + "/"

	main := header()
	main.block(`provider "azurerm"`, "#", " features {} is required by the provider.")
	main.block(`resource "azurerm_resource_group" "main"`, "name", `"${local.prefix}-rg"`, "location", "var.location", "tags", "local.tags")
	call := func(name string, attributes ...string) {
		main.block(fmt.Sprintf("module %q", name), append([]string{"source", q("../../modules/" + name)}, attributes...)...)
	}
	common := []string{"prefix", "local.prefix", "location", "var.location", "resource_group_name", "azurerm_resource_group.main.name"}
	call("network", append(common, "address_space", "var.address_space", "enable_ddos_protection", "var.enable_ddos_protection")...)
	call("monitoring", append(common, "log_retention_days", "var.log_retention_days", "alert_email", "var.alert_email")...)
	main.comment("Overseer は enable_overseer で切り替える。false の環境ではモジュールごと作らない (ADR 0002)。")
	call("overseer", append([]string{"count", "var.enable_overseer ? 1 : 0"}, append(common, "workspace_id", "module.monitoring.workspace_id")...)...)
	call("keyvault", append(common, "subnet_id", `module.network.subnet_ids["data"]`, "enable_private_endpoint", onOff(env.name != "dev"))...)
	call("app", append(common, "subnet_id", `module.network.subnet_ids["app"]`, "min_replicas", "var.app_min_replicas", "max_replicas", "var.app_max_replicas", "workspace_id", "module.monitoring.workspace_id")...)
	call("database", append(common, "sku_name", "var.db_sku", "storage_mb", "var.db_storage_mb", "backup_retention_days", "var.backup_retention_days")...)
	call("storage", common...)
	call("frontdoor", append(common, "enable_waf", "var.enable_waf")...)
	main.comment("Defender for Cloud の有料プランは SOC の道具一式として enable_soc_tooling でまとめて止める。")
	call("defender", "count", "var.enable_soc_tooling ? 1 : 0")
	main.comment("バックアップは enable_backup が true の環境でだけ作る (ADR 0004)。")
	call("backup", append([]string{"count", "var.enable_backup ? 1 : 0"}, append(common, "retention_days", "var.backup_retention_days")...)...)

	for i, service := range names {
		if i%4 == 0 {
			main.comment(fmt.Sprintf("%s のリソースは専用のリソースグループに置く。費用を service タグで分けるため。", service))
		}
		main.block(fmt.Sprintf("resource %q %q", "azurerm_resource_group", service), "name", q("${local.prefix}-"+service+"-rg"), "location", "var.location", "tags", `merge(local.tags, { service = "`+service+`" })`)
		main.block(fmt.Sprintf("resource %q %q", "azurerm_user_assigned_identity", service), "name", q("${local.prefix}-"+service+"-id"), "location", "var.location", "resource_group_name", "azurerm_resource_group."+service+".name")
		if i%3 == 0 {
			main.comment("シークレットを読むだけの権限。書き込み権限は付けない (WI #4188)。")
		}
		main.block(fmt.Sprintf("resource %q %q", "azurerm_role_assignment", service+"_kv_reader"), "scope", "module.keyvault.key_vault_id", "role_definition_name", q("Key Vault Secrets User"), "principal_id", "azurerm_user_assigned_identity."+service+".principal_id")
		main.block(fmt.Sprintf("resource %q %q", "azurerm_role_assignment", service+"_blob"), "scope", "module.storage.account_id", "role_definition_name", q("Storage Blob Data Contributor"), "principal_id", "azurerm_user_assigned_identity."+service+".principal_id")
		main.block(fmt.Sprintf("resource %q %q", "azurerm_monitor_metric_alert", service+"_errors"), "name", q("${local.prefix}-"+service+"-5xx"), "resource_group_name", "azurerm_resource_group."+service+".name", "scopes", "[module.app.environment_id]", "severity", strconv.Itoa(1+i%3), "frequency", q("PT5M"))
	}
	files[dir+"main.tf"] = main.String()

	variables := header()
	variables.variable("location", "string", "", q("japaneast"), false)
	variables.variable("address_space", "list(string)", "この環境の VNet のアドレス空間", "", false)
	variables.variable("log_retention_days", "number", "Log Analytics のログの保持日数 (ADR 0001)", "30", false)
	variables.variable("enable_overseer", "bool", "Cloud Log Overseer を有効にするか。false にすると Overseer のリソースを作らない (ADR 0002)。", "false", false)
	variables.variable("enable_soc_tooling", "bool", "SOC 向けの有料ツールを使うか", "false", false)
	variables.variable("enable_backup", "bool", "Recovery Services のバックアップを作るか", "false", false)
	variables.variable("enable_waf", "bool", "Front Door の WAF ポリシーを作るか (ADR 0003)", "false", false)
	variables.variable("enable_ddos_protection", "bool", "DDoS Protection プランを VNet に付けるか", "false", false)
	variables.variable("backup_retention_days", "number", "バックアップの保持日数 (ADR 0004)", "7", false)
	variables.variable("db_sku", "string", "PostgreSQL フレキシブルサーバーの SKU", q("B_Standard_B1ms"), false)
	variables.variable("db_storage_mb", "number", "", "32768", false)
	variables.variable("app_min_replicas", "number", "コンテナーアプリの最小レプリカ数", "0", false)
	variables.variable("app_max_replicas", "number", "コンテナーアプリの最大レプリカ数", "2", false)
	variables.variable("alert_email", "string", "アラートの通知先", "", true)
	variables.variable("cost_center", "string", "費用を配賦するコストセンター", "", false)
	files[dir+"variables.tf"] = variables.String()

	tfvars := header()
	tfvars.line("address_space = [%q]", env.addressSpace)
	tfvars.line("")
	tfvars.comment(env.retentionWhy)
	tfvars.line("log_retention_days = %d", env.logRetention)
	tfvars.line("")
	tfvars.comment(env.overseerWhy)
	tfvars.line("enable_overseer = %s", onOff(env.overseer))
	tfvars.line("")
	tfvars.comment(env.backupWhy)
	tfvars.line("enable_backup         = %s", onOff(env.backup))
	tfvars.line("backup_retention_days = %d", env.backupRetention)
	tfvars.line("enable_waf            = %s", onOff(env.waf))
	tfvars.line("enable_soc_tooling    = %s", onOff(env.overseer))
	tfvars.line("enable_ddos_protection = %s", onOff(env.ddos))
	tfvars.line("")
	tfvars.line("db_sku        = %q", env.dbSKU)
	tfvars.line("db_storage_mb = %d", env.dbStorageMB)
	tfvars.line("")
	tfvars.line("app_min_replicas = %d", env.minReplicas)
	tfvars.line("app_max_replicas = %d", env.maxReplicas)
	tfvars.line("")
	tfvars.line("alert_email = %q", "ops-"+env.name+"@example.invalid")
	tfvars.line("cost_center = %q", "CC-"+strconv.Itoa(7700+len(env.name)*11))
	files[dir+"terraform.tfvars"] = tfvars.String()

	locals := header()
	locals.block("locals", "prefix", q("hoshizora-"+env.name), "tags", `{ environment = "`+env.name+`", cost_center = var.cost_center }`)
	files[dir+"locals.tf"] = locals.String()

	outputs := header()
	outputs.block(`output "resource_group_name"`, "value", "azurerm_resource_group.main.name")
	outputs.block(`output "workspace_id"`, "value", "module.monitoring.workspace_id")
	files[dir+"outputs.tf"] = outputs.String()
}

// module writes a module: its resources, its variables and its outputs.
type module struct {
	dir                      string
	main, variables, outputs *hcl
	declared                 map[string]bool
}

func newModule(dir string) *module {
	return &module{dir: dir, main: header(), variables: header(), outputs: header(), declared: map[string]bool{}}
}

func (m *module) variable(name, kind, description, defaultValue string) {
	if m.declared[name] {
		return
	}
	m.declared[name] = true
	m.variables.variable(name, kind, description, defaultValue, false)
}

func (m *module) output(name, value string) {
	m.outputs.block(fmt.Sprintf("output %q", name), "value", value)
}

func (m *module) write(files map[string]string) {
	files[m.dir+"main.tf"] = m.main.String()
	files[m.dir+"variables.tf"] = m.variables.String()
	files[m.dir+"outputs.tf"] = m.outputs.String()
}

func azureModule(name string) *module {
	m := newModule("azure/modules/" + name + "/")
	m.variable("prefix", "string", "", "")
	m.variable("location", "string", "", "")
	m.variable("resource_group_name", "string", "", "")
	return m
}

func writeAzureModules(files map[string]string) {
	network := azureModule("network")
	network.variable("address_space", "list(string)", "", "")
	network.variable("enable_ddos_protection", "bool", "DDoS Protection プランを付けるか", "false")
	network.variable("subnets", "map(string)", "", `{ app = "app", data = "data", edge = "edge" }`)
	network.main.block(`resource "azurerm_virtual_network" "main"`, "name", `"${var.prefix}-vnet"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "address_space", "var.address_space")
	network.main.block(`resource "azurerm_subnet" "main"`, "for_each", "var.subnets", "name", "each.value", "resource_group_name", "var.resource_group_name", "virtual_network_name", "azurerm_virtual_network.main.name")
	network.main.comment("DDoS Protection は月額が大きいので本番だけ (enable_ddos_protection)。")
	network.main.block(`resource "azurerm_network_ddos_protection_plan" "main"`, "count", "var.enable_ddos_protection ? 1 : 0", "name", `"${var.prefix}-ddos"`, "location", "var.location", "resource_group_name", "var.resource_group_name")
	network.main.block(`resource "azurerm_network_security_group" "app"`, "name", `"${var.prefix}-nsg-app"`, "location", "var.location", "resource_group_name", "var.resource_group_name")
	for i, port := range []string{"443", "5432", "6379", "8080"} {
		network.main.block(fmt.Sprintf(`resource "azurerm_network_security_rule" "allow_%s"`, port), "name", q("allow-"+port), "priority", strconv.Itoa(100+i*10), "direction", q("Inbound"), "access", q("Allow"), "protocol", q("Tcp"), "destination_port_range", q(port), "resource_group_name", "var.resource_group_name", "network_security_group_name", "azurerm_network_security_group.app.name")
	}
	network.main.block(`resource "azurerm_route_table" "main"`, "name", `"${var.prefix}-rt"`, "location", "var.location", "resource_group_name", "var.resource_group_name")
	for _, zone := range []string{"vault", "postgres", "blob"} {
		network.main.block(fmt.Sprintf(`resource "azurerm_private_dns_zone" %q`, zone), "name", q("privatelink."+zone+".example.invalid"), "resource_group_name", "var.resource_group_name")
	}
	network.output("subnet_ids", "{ for key, subnet in azurerm_subnet.main : key => subnet.id }")
	network.write(files)

	monitoring := azureModule("monitoring")
	monitoring.variable("log_retention_days", "number", "Log Analytics のログの保持日数 (ADR 0001)", "30")
	monitoring.variable("alert_email", "string", "", "")
	monitoring.main.comment("ADR 0001: 保持期間は環境ごとに決める。既定は 30 日。")
	monitoring.main.block(`resource "azurerm_log_analytics_workspace" "main"`, "name", `"${var.prefix}-law"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "sku", q("PerGB2018"), "retention_in_days", "var.log_retention_days")
	monitoring.main.block(`resource "azurerm_storage_account" "logs"`, "name", `"${replace(var.prefix, "-", "")}logs"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "account_tier", q("Standard"), "account_replication_type", q("GRS"))
	monitoring.main.block(`resource "azurerm_monitor_action_group" "ops"`, "name", `"${var.prefix}-ag-ops"`, "resource_group_name", "var.resource_group_name", "short_name", q("ops"), "email", "var.alert_email")
	for _, target := range []string{"activity", "network", "database"} {
		monitoring.main.block(fmt.Sprintf(`resource "azurerm_monitor_diagnostic_setting" %q`, target), "name", q("${var.prefix}-diag-"+target), "log_analytics_workspace_id", "azurerm_log_analytics_workspace.main.id", "storage_account_id", "azurerm_storage_account.logs.id")
	}
	monitoring.output("workspace_id", "azurerm_log_analytics_workspace.main.id")
	monitoring.write(files)

	overseer := azureModule("overseer")
	overseer.variable("workspace_id", "string", "Overseer を載せる Log Analytics ワークスペース", "")
	overseer.main.comment("このモジュールは呼び出し側の count (enable_overseer) で丸ごと有効・無効を切り替える。")
	overseer.main.block(`resource "azurerm_sentinel_log_analytics_workspace_onboarding" "main"`, "workspace_id", "var.workspace_id")
	overseer.main.comment("検知ルールは SOC チームが四半期ごとに見直す。")
	for i, rule := range []string{"impossible_travel", "mass_download", "privilege_escalation", "key_vault_access", "failed_logins", "new_admin", "resource_deletion", "public_ip_created"} {
		overseer.main.block(fmt.Sprintf(`resource "azurerm_sentinel_alert_rule_scheduled" %q`, rule), "name", q(rule), "log_analytics_workspace_id", "azurerm_sentinel_log_analytics_workspace_onboarding.main.workspace_id", "display_name", q("Hoshizora "+rule), "severity", q([]string{"High", "Medium", "Low"}[i%3]), "query_frequency", q("PT1H"))
	}
	for _, connector := range []string{"azure_active_directory", "azure_security_center", "threat_intelligence"} {
		overseer.main.block(fmt.Sprintf(`resource "azurerm_sentinel_data_connector_%s" "main"`, connector), "name", q(connector), "log_analytics_workspace_id", "azurerm_sentinel_log_analytics_workspace_onboarding.main.workspace_id")
	}
	overseer.main.block(`resource "azurerm_sentinel_automation_rule" "close_benign"`, "name", q("close-benign"), "log_analytics_workspace_id", "azurerm_sentinel_log_analytics_workspace_onboarding.main.workspace_id", "order", "1", "display_name", q("Close benign incidents"))
	overseer.write(files)

	keyvault := azureModule("keyvault")
	keyvault.variable("subnet_id", "string", "", "")
	keyvault.variable("enable_private_endpoint", "bool", "Key Vault にプライベートエンドポイントを付けるか", "false")
	keyvault.main.block(`resource "azurerm_key_vault" "main"`, "name", `"${var.prefix}-kv"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "sku_name", q("standard"), "purge_protection_enabled", "true", "soft_delete_retention_days", "90")
	keyvault.main.comment("dev はプライベートエンドポイントなし。社内からの接続だけで足りるため。")
	keyvault.main.block(`resource "azurerm_private_endpoint" "vault"`, "count", "var.enable_private_endpoint ? 1 : 0", "name", `"${var.prefix}-pe-kv"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "subnet_id", "var.subnet_id")
	keyvault.main.block(`resource "azurerm_key_vault_secret" "database_password"`, "name", q("database-password"), "key_vault_id", "azurerm_key_vault.main.id", "value_wo", "null")
	keyvault.output("key_vault_id", "azurerm_key_vault.main.id")
	keyvault.write(files)

	app := azureModule("app")
	app.variable("subnet_id", "string", "", "")
	app.variable("workspace_id", "string", "", "")
	app.variable("min_replicas", "number", "最小レプリカ数", "0")
	app.variable("max_replicas", "number", "最大レプリカ数", "2")
	app.variable("apps", "map(string)", "", `{ api = "api", worker = "worker", batch = "batch" }`)
	app.main.block(`resource "azurerm_container_app_environment" "main"`, "name", `"${var.prefix}-cae"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "log_analytics_workspace_id", "var.workspace_id", "infrastructure_subnet_id", "var.subnet_id")
	app.main.comment("batch は二重起動を防ぐため revision_mode を Single のままにする (WI #4203)。")
	app.main.block(`resource "azurerm_container_app" "main"`, "for_each", "var.apps", "name", `"${var.prefix}-${each.key}"`, "container_app_environment_id", "azurerm_container_app_environment.main.id", "resource_group_name", "var.resource_group_name", "revision_mode", q("Single"), "min_replicas", "var.min_replicas", "max_replicas", "var.max_replicas")
	app.main.block(`resource "azurerm_user_assigned_identity" "app"`, "name", `"${var.prefix}-app-id"`, "location", "var.location", "resource_group_name", "var.resource_group_name")
	app.output("environment_id", "azurerm_container_app_environment.main.id")
	app.write(files)

	database := azureModule("database")
	database.variable("sku_name", "string", "PostgreSQL の SKU", "")
	database.variable("storage_mb", "number", "", "32768")
	database.variable("backup_retention_days", "number", "PostgreSQL の自動バックアップの保持日数", "7")
	database.main.block(`resource "azurerm_postgresql_flexible_server" "main"`, "name", `"${var.prefix}-pg"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "sku_name", "var.sku_name", "storage_mb", "var.storage_mb", "backup_retention_days", "var.backup_retention_days", "version", q("16"))
	for _, name := range []string{"orders", "billing", "ledger"} {
		database.main.block(fmt.Sprintf(`resource "azurerm_postgresql_flexible_server_database" %q`, name), "name", q(name), "server_id", "azurerm_postgresql_flexible_server.main.id", "charset", q("UTF8"))
	}
	database.main.comment("接続は VNet 内からだけ。パブリックアクセスは監査で指摘されたため閉じた。")
	database.main.block(`resource "azurerm_postgresql_flexible_server_configuration" "require_secure_transport"`, "name", q("require_secure_transport"), "server_id", "azurerm_postgresql_flexible_server.main.id", "value", q("on"))
	database.main.block(`resource "azurerm_postgresql_flexible_server_configuration" "log_connections"`, "name", q("log_connections"), "server_id", "azurerm_postgresql_flexible_server.main.id", "value", q("on"))
	database.write(files)

	storage := azureModule("storage")
	storage.variable("containers", "map(string)", "", `{ uploads = "private", exports = "private" }`)
	storage.main.block(`resource "azurerm_storage_account" "main"`, "name", `"${replace(var.prefix, "-", "")}data"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "account_tier", q("Standard"), "account_replication_type", q("ZRS"), "allow_nested_items_to_be_public", "false")
	storage.main.block(`resource "azurerm_storage_container" "main"`, "for_each", "var.containers", "name", "each.key", "storage_account_id", "azurerm_storage_account.main.id", "container_access_type", "each.value")
	storage.main.comment("30 日で cool、180 日でアーカイブ。エクスポートは監査で 1 年残す (NFR-1)。")
	storage.main.block(`resource "azurerm_storage_management_policy" "main"`, "storage_account_id", "azurerm_storage_account.main.id", "tier_to_cool_after_days", "30", "tier_to_archive_after_days", "180")
	storage.output("account_id", "azurerm_storage_account.main.id")
	storage.write(files)

	frontdoor := azureModule("frontdoor")
	frontdoor.variable("enable_waf", "bool", "WAF ポリシーを作るか (ADR 0003)", "false")
	frontdoor.main.block(`resource "azurerm_cdn_frontdoor_profile" "main"`, "name", `"${var.prefix}-fd"`, "resource_group_name", "var.resource_group_name", "sku_name", q("Premium_AzureFrontDoor"))
	frontdoor.main.block(`resource "azurerm_cdn_frontdoor_endpoint" "main"`, "name", `"${var.prefix}-fd-ep"`, "cdn_frontdoor_profile_id", "azurerm_cdn_frontdoor_profile.main.id")
	frontdoor.main.block(`resource "azurerm_cdn_frontdoor_origin_group" "main"`, "name", q("apps"), "cdn_frontdoor_profile_id", "azurerm_cdn_frontdoor_profile.main.id")
	frontdoor.main.comment("WAF は enable_waf が false の環境 (dev) では作らない (ADR 0003)。")
	frontdoor.main.block(`resource "azurerm_cdn_frontdoor_firewall_policy" "main"`, "count", "var.enable_waf ? 1 : 0", "name", `"${replace(var.prefix, "-", "")}waf"`, "resource_group_name", "var.resource_group_name", "sku_name", q("Premium_AzureFrontDoor"), "mode", q("Prevention"))
	frontdoor.main.block(`resource "azurerm_cdn_frontdoor_security_policy" "main"`, "count", "var.enable_waf ? 1 : 0", "name", q("waf"), "cdn_frontdoor_profile_id", "azurerm_cdn_frontdoor_profile.main.id")
	frontdoor.write(files)

	defender := newModule("azure/modules/defender/")
	for _, plan := range []string{"VirtualMachines", "StorageAccounts", "KeyVaults", "OpenSourceRelationalDatabases"} {
		defender.main.block(fmt.Sprintf(`resource "azurerm_security_center_subscription_pricing" %q`, plan), "tier", q("Standard"), "resource_type", q(plan))
	}
	defender.write(files)

	backup := azureModule("backup")
	backup.variable("retention_days", "number", "バックアップの保持日数 (ADR 0004)", "7")
	backup.main.block(`resource "azurerm_recovery_services_vault" "main"`, "name", `"${var.prefix}-rsv"`, "location", "var.location", "resource_group_name", "var.resource_group_name", "sku", q("Standard"), "soft_delete_enabled", "true")
	backup.main.block(`resource "azurerm_backup_policy_file_share" "daily"`, "name", q("daily"), "resource_group_name", "var.resource_group_name", "recovery_vault_name", "azurerm_recovery_services_vault.main.name", "retention_daily_count", "var.retention_days")
	backup.main.block(`resource "azurerm_data_protection_backup_policy_postgresql_flexible_server" "daily"`, "name", q("pg-daily"), "default_retention_duration", `"P${var.retention_days}D"`)
	backup.write(files)
}
