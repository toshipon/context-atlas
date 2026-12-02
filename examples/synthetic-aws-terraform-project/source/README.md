# Kumo infrastructure (synthetic)

Made-up Terraform for a made-up shop. `env/prod` calls the modules under `modules/`:
`network` (the VPC, subnets and security groups), `data` (the orders database and the receipts
bucket) and `app` (the API on ECS, the receipt writer on Lambda and their alarms).
