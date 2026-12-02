# Synthetic fixture. Not a deployable configuration. Every value here is invented.

region      = "ap-northeast-1"
environment = "prod"
vpc_cidr    = "10.30.0.0/16"

private_subnets = {
  a = "10.30.1.0/24"
  c = "10.30.2.0/24"
}

# The egress range of the office (KUMO-212).
office_cidr = "198.51.100.0/24"

db_instance_class = "db.r6g.large"

# 監査要件により本番は 35 日 (KUMO-198)。
backup_retention_days = 35

api_desired_count = 4
admin_ami         = "ami-00000000000000000"

# Declared sensitive: neither value is repeated in an index.
db_password = "synthetic-db-password-not-real"
ops_email   = "oncall-kumo@example.invalid"
