location         = "japaneast"
tenant_id        = "00000000-0000-0000-0000-000000000000"
purge_protection = false
address_space    = ["10.10.0.0/16"]

subnet_prefixes = {
  app       = "10.10.0.0/23"
  data      = "10.10.2.0/24"
  endpoints = "10.10.3.0/24"
}

log_retention_in_days      = 30
database_sku               = "B_Standard_B1ms"
database_storage_mb        = 32768
database_high_availability = "Disabled"

api = {
  image        = "kumo.invalid/api:dev"
  cpu          = 0.25
  memory       = "0.5Gi"
  min_replicas = 0
  max_replicas = 1
}

worker = {
  image        = "kumo.invalid/worker:dev"
  cpu          = 0.25
  memory       = "0.5Gi"
  min_replicas = 0
  max_replicas = 1
}
