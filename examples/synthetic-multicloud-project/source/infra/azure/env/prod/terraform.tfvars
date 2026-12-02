location         = "japaneast"
tenant_id        = "00000000-0000-0000-0000-000000000000"
purge_protection = true
address_space    = ["10.30.0.0/16"]

subnet_prefixes = {
  app       = "10.30.0.0/23"
  data      = "10.30.2.0/24"
  endpoints = "10.30.3.0/24"
}

# REQ-103: 本番のログは 90 日以上保持する。
log_retention_in_days      = 90
database_sku               = "GP_Standard_D4ds_v5"
database_storage_mb        = 131072
database_high_availability = "ZoneRedundant"

api = {
  image        = "kumo.invalid/api:prod"
  cpu          = 1
  memory       = "2Gi"
  min_replicas = 2
  max_replicas = 10
}

worker = {
  image        = "kumo.invalid/worker:prod"
  cpu          = 1
  memory       = "2Gi"
  min_replicas = 2
  max_replicas = 6
}

waf_mode = "Prevention"
