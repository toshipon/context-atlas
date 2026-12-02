package largeproject

// Query is a question a reader of the project types into search, with the entities that
// answer it: a hit is any of them among the first results. The queries were written before
// search was measured with them, from what the project was written to hold, and are not
// edited to make a number come out.
type Query struct {
	Text string
	// IDs of entities, any one of which answers the query.
	Answers []string
}

var (
	azureEnvs = []string{"dev", "stg", "prod", "dr"}
	awsEnvs   = []string{"dev", "stg", "prod"}
)

// each is the entity of a suffix in every environment of a cloud, and in its modules when a
// module is named: `config:azure/env/dev/var.enable_overseer` and so on.
func each(kind, cloud string, envs []string, suffix string) []string {
	out := make([]string, 0, len(envs))
	for _, env := range envs {
		out = append(out, kind+":"+cloud+"/env/"+env+"/"+suffix)
	}
	return out
}

func join(lists ...[]string) []string {
	var out []string
	for _, list := range lists {
		out = append(out, list...)
	}
	return out
}

// Queries is the fixed set search is measured with on this project.
func Queries() []Query {
	return []Query{
		{"disable Overseer", join(
			each("config", "azure", azureEnvs, "var.enable_overseer"),
			each("config", "azure", azureEnvs, "terraform.tfvars/enable_overseer"),
			each("config", "azure", azureEnvs, "module.overseer/count"),
			each("module", "azure", azureEnvs, "module.overseer"),
		)},
		{"Overseer を無効にする", join(
			each("config", "azure", azureEnvs, "var.enable_overseer"),
			each("config", "azure", azureEnvs, "terraform.tfvars/enable_overseer"),
			each("config", "azure", azureEnvs, "module.overseer/count"),
		)},
		{"why is Overseer only in production", []string{"decision:adr-0002",
			"config:azure/env/prod/terraform.tfvars/enable_overseer", "config:azure/env/dev/terraform.tfvars/enable_overseer"}},
		{"log retention in production", []string{"config:azure/env/prod/terraform.tfvars/log_retention_days",
			"config:azure/env/prod/var.log_retention_days", "config:aws/env/prod/terraform.tfvars/log_retention_days", "decision:adr-0001"}},
		{"ログの保持期間", join(
			each("config", "azure", azureEnvs, "var.log_retention_days"),
			each("config", "azure", azureEnvs, "terraform.tfvars/log_retention_days"),
			[]string{"config:azure/modules/monitoring/var.log_retention_days", "decision:adr-0001"},
		)},
		{"backup retention days", join(
			each("config", "azure", azureEnvs, "var.backup_retention_days"),
			each("config", "azure", azureEnvs, "terraform.tfvars/backup_retention_days"),
			[]string{"config:azure/modules/backup/var.retention_days", "decision:adr-0004"},
		)},
		{"turn off the WAF", join(
			each("config", "azure", azureEnvs, "var.enable_waf"),
			each("config", "azure", azureEnvs, "terraform.tfvars/enable_waf"),
			[]string{"config:azure/modules/frontdoor/var.enable_waf", "config:azure/modules/frontdoor/azurerm_cdn_frontdoor_firewall_policy.main/count", "decision:adr-0003"},
		)},
		{"DDoS protection", join(
			each("config", "azure", azureEnvs, "var.enable_ddos_protection"),
			[]string{"resource:azure/modules/network/azurerm_network_ddos_protection_plan.main", "config:azure/modules/network/var.enable_ddos_protection"},
		)},
		{"NAT gateway", join(
			each("config", "aws", awsEnvs, "var.enable_nat_gateway"),
			[]string{"resource:aws/modules/vpc/aws_nat_gateway.main", "config:aws/modules/vpc/var.enable_nat_gateway", "decision:adr-0006"},
		)},
		{"is GuardDuty enabled in dev", join(
			each("config", "aws", awsEnvs, "var.enable_guardduty"),
			each("config", "aws", awsEnvs, "terraform.tfvars/enable_guardduty"),
			each("config", "aws", awsEnvs, "module.guardduty/count"),
		)},
		{"RDS deletion protection", join(
			each("config", "aws", awsEnvs, "var.db_deletion_protection"),
			each("config", "aws", awsEnvs, "terraform.tfvars/db_deletion_protection"),
			[]string{"config:aws/modules/rds/aws_db_instance.orders/deletion_protection", "config:aws/modules/rds/var.deletion_protection", "decision:adr-0005"},
		)},
		{"private endpoint for key vault", []string{"resource:azure/modules/keyvault/azurerm_private_endpoint.vault",
			"config:azure/modules/keyvault/var.enable_private_endpoint", "config:azure/modules/keyvault/azurerm_private_endpoint.vault/count"}},
		{"who can read key vault secrets", each("resource", "azure", azureEnvs, "azurerm_role_assignment.orders_kv_reader")},
		{"orders queue", each("resource", "aws", awsEnvs, "aws_sqs_queue.orders")},
		{"public access to buckets", []string{"resource:aws/modules/s3/aws_s3_bucket_public_access_block.uploads", "requirement:NFR-3"}},
		{"container app replicas", join(
			each("config", "azure", azureEnvs, "var.app_min_replicas"),
			each("config", "azure", azureEnvs, "var.app_max_replicas"),
			[]string{"config:azure/modules/app/var.min_replicas", "config:azure/modules/app/var.max_replicas"},
		)},
		{"PostgreSQL SKU", join(
			each("config", "azure", azureEnvs, "var.db_sku"),
			each("config", "azure", azureEnvs, "terraform.tfvars/db_sku"),
			[]string{"config:azure/modules/database/var.sku_name", "config:azure/modules/database/azurerm_postgresql_flexible_server.main/sku_name"},
		)},
		{"VPC flow logs", []string{"resource:aws/modules/vpc/aws_flow_log.main"}},
		{"storage lifecycle archive", []string{"resource:azure/modules/storage/azurerm_storage_management_policy.main",
			"config:azure/modules/storage/azurerm_storage_management_policy.main/tier_to_archive_after_days"}},
		{"turn off Defender plans", join(
			each("config", "azure", azureEnvs, "var.enable_soc_tooling"),
			each("config", "azure", azureEnvs, "terraform.tfvars/enable_soc_tooling"),
			each("config", "azure", azureEnvs, "module.defender/count"),
		)},
		{"alert email address", join(
			each("config", "azure", azureEnvs, "var.alert_email"),
			[]string{"config:azure/modules/monitoring/var.alert_email"},
		)},
	}
}
