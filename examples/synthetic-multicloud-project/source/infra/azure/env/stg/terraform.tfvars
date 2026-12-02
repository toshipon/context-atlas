location         = "japaneast"
tenant_id        = "00000000-0000-0000-0000-000000000000"
purge_protection = true
address_space    = ["10.20.0.0/16"]

subnet_prefixes = {
  app       = "10.20.0.0/23"
  data      = "10.20.2.0/24"
  endpoints = "10.20.3.0/24"
}

log_retention_in_days      = 30
database_sku               = "GP_Standard_D2ds_v5"
database_storage_mb        = 65536
database_high_availability = "Disabled"

api = {
  image        = "kumo.invalid/api:stg"
  cpu          = 0.5
  memory       = "1Gi"
  min_replicas = 1
  max_replicas = 3
}

worker = {
  image        = "kumo.invalid/worker:stg"
  cpu          = 0.5
  memory       = "1Gi"
  min_replicas = 1
  max_replicas = 2
}

# 誤検知を確かめる間は検出モードで動かす (ADR 0002)。
waf_mode = "Detection"
