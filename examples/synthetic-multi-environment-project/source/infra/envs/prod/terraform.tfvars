# Synthetic fixture. Not a deployable configuration. Every value is invented.

address_space = ["10.30.0.0/16"]
app_replicas  = 4
# Audit requirement (WI #9001, invented): production keeps Overseer on.
enable_overseer    = true
log_retention_days = 365
