# Synthetic fixture. Not a deployable configuration. Every value here is invented.

location      = "japaneast"
address_space = ["10.20.0.0/16"]

# 社内プロキシの出口アドレス (WI #4127)
allowed_source_ranges = ["203.0.113.10/32", "203.0.113.11/32"]

# 監査要件により本番のログは 1 年間保持する (WI #4310)。
log_retention_days = 365

cost_center                = "CC-7781"
shared_key_vault_name      = "tsumiki-shared-kv"
shared_resource_group_name = "tsumiki-shared-rg"

container_apps_sizing = {
  core_api = {
    image        = "registry.example.invalid/tsumiki/user-api:1.4.2"
    cpu          = 1.0
    memory       = "2Gi"
    min_replicas = 2
    max_replicas = 6
  }
  batch = {
    image  = "registry.example.invalid/tsumiki/batch:0.9.0"
    cpu    = 0.5
    memory = "1Gi"
    # WI #4203: バッチは常に 1 台。スケールアウトさせない。
    min_replicas = 1
    max_replicas = 1
  }
}

# The variable is declared sensitive, so its value must not be repeated in an index.
ops_contact = "oncall-prod@example.invalid"

# Not a credential: a made-up value under a name that suggests one, which must be withheld.
deploy_client_secret = "synthetic-value-not-a-secret"
