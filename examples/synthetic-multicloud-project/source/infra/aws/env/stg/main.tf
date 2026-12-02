module "network" {
  source      = "../../modules/network"
  environment = "stg"
  cidr_block  = var.cidr_block
}

module "storage" {
  source      = "../../modules/storage"
  environment = "stg"
}

module "ingest" {
  source             = "../../modules/ingest"
  environment        = "stg"
  memory_size        = var.lambda_memory_size
  subnet_ids         = module.network.subnet_ids
  security_group_id  = module.network.security_group_id
  table_name         = module.storage.table_name
  bucket_name        = module.storage.bucket_name
  assume_role_policy = var.assume_role_policy
  access_policy      = var.access_policy
}

module "alarms" {
  source      = "../../modules/alarms"
  environment = "stg"
  queue_name  = module.ingest.queue_name
}
