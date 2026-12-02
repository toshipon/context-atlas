package largeproject

import (
	"fmt"
	"strconv"
)

func writeAWSEnvironment(files map[string]string, env environment, names []string) {
	dir := "aws/env/" + env.name + "/"

	main := header()
	main.block(`provider "aws"`, "region", "var.region")
	call := func(name string, attributes ...string) {
		main.block(fmt.Sprintf("module %q", name), append([]string{"source", q("../../modules/" + name)}, attributes...)...)
	}
	call("vpc", "name", "local.name", "cidr_block", "var.cidr_block", "enable_nat_gateway", "var.enable_nat_gateway")
	call("rds", "name", "local.name", "subnet_ids", "module.vpc.private_subnet_ids", "instance_class", "var.db_instance_class", "allocated_storage", "var.db_allocated_storage", "backup_retention_period", "var.db_backup_retention_period", "deletion_protection", "var.db_deletion_protection")
	call("ecs", "name", "local.name", "subnet_ids", "module.vpc.private_subnet_ids", "desired_count", "var.ecs_desired_count", "max_count", "var.ecs_max_count")
	call("s3", "name", "local.name")
	main.comment("GuardDuty は stg と prod だけ。dev は費用を抑えるため止めている。")
	call("guardduty", "count", "var.enable_guardduty ? 1 : 0", "name", "local.name")
	call("waf", "name", "local.name", "load_balancer_arn", "module.ecs.load_balancer_arn")

	for i, service := range names {
		main.block(fmt.Sprintf("resource %q %q", "aws_iam_role", service), "name", q("${local.name}-"+service), "assume_role_policy", "data.aws_iam_policy_document.ecs_tasks.json")
		main.block(fmt.Sprintf("resource %q %q", "aws_iam_role_policy_attachment", service), "role", "aws_iam_role."+service+".name", "policy_arn", q("arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"))
		if i%4 == 1 {
			main.comment("ログの保持期間は環境の log_retention_days に従う。")
		}
		main.block(fmt.Sprintf("resource %q %q", "aws_cloudwatch_log_group", service), "name", q("/hoshizora/${local.name}/"+service), "retention_in_days", "var.log_retention_days")
		if i%5 == 0 {
			main.comment(fmt.Sprintf("%s のキューは 4 日で捨てる。再送は呼び出し側が持つ。", service))
		}
		main.block(fmt.Sprintf("resource %q %q", "aws_sqs_queue", service), "name", q("${local.name}-"+service), "message_retention_seconds", "345600", "visibility_timeout_seconds", strconv.Itoa(30+i*5))
		main.block(fmt.Sprintf("resource %q %q", "aws_ssm_parameter", service+"_config"), "name", q("/hoshizora/${local.name}/"+service+"/config"), "type", q("String"), "value", q("{}"))
	}
	main.block(`data "aws_iam_policy_document" "ecs_tasks"`, "#", " Lets ECS tasks assume the roles above.")
	files[dir+"main.tf"] = main.String()

	variables := header()
	variables.variable("region", "string", "", q("ap-northeast-1"), false)
	variables.variable("cidr_block", "string", "VPC の CIDR", "", false)
	variables.variable("enable_nat_gateway", "bool", "NAT Gateway を置くか。false の環境は VPC エンドポイントだけで外に出る (ADR 0006)。", "false", false)
	variables.variable("enable_guardduty", "bool", "GuardDuty を有効にするか", "false", false)
	variables.variable("db_instance_class", "string", "RDS のインスタンスクラス", q("db.t4g.micro"), false)
	variables.variable("db_allocated_storage", "number", "RDS のストレージ (GB)", "20", false)
	variables.variable("db_backup_retention_period", "number", "RDS の自動バックアップの保持日数 (ADR 0005)", "1", false)
	variables.variable("db_deletion_protection", "bool", "RDS の削除保護 (ADR 0005)", "false", false)
	variables.variable("ecs_desired_count", "number", "ECS サービスのタスク数", "1", false)
	variables.variable("ecs_max_count", "number", "", "2", false)
	variables.variable("log_retention_days", "number", "CloudWatch Logs の保持日数", "14", false)
	files[dir+"variables.tf"] = variables.String()

	tfvars := header()
	tfvars.line("cidr_block = %q", env.addressSpace)
	tfvars.line("")
	if env.natGateway {
		tfvars.comment("本番だけ NAT Gateway を置く (ADR 0006)。")
	} else {
		tfvars.comment("NAT Gateway は時間課金なので置かない (ADR 0006)。")
	}
	tfvars.line("enable_nat_gateway = %s", onOff(env.natGateway))
	tfvars.line("enable_guardduty   = %s", onOff(env.guardDuty))
	tfvars.line("")
	tfvars.line("db_instance_class    = %q", env.dbSKU)
	tfvars.line("db_allocated_storage = %d", env.dbStorageMB)
	tfvars.comment(env.backupWhy)
	tfvars.line("db_backup_retention_period = %d", env.backupRetention)
	tfvars.line("db_deletion_protection     = %s", onOff(env.backup))
	tfvars.line("")
	tfvars.line("ecs_desired_count = %d", env.minReplicas)
	tfvars.line("ecs_max_count     = %d", env.maxReplicas)
	tfvars.comment(env.retentionWhy)
	tfvars.line("log_retention_days = %d", env.logRetention)
	files[dir+"terraform.tfvars"] = tfvars.String()

	locals := header()
	locals.block("locals", "name", q("hoshizora-"+env.name))
	files[dir+"locals.tf"] = locals.String()
}

func awsModule(name string) *module {
	m := newModule("aws/modules/" + name + "/")
	m.variable("name", "string", "", "")
	return m
}

func writeAWSModules(files map[string]string) {
	vpc := awsModule("vpc")
	vpc.variable("cidr_block", "string", "", "")
	vpc.variable("enable_nat_gateway", "bool", "NAT Gateway を置くか (ADR 0006)", "false")
	vpc.variable("private_subnets", "map(string)", "", `{ a = "10.0.1.0/24", c = "10.0.2.0/24", d = "10.0.3.0/24" }`)
	vpc.main.block(`resource "aws_vpc" "main"`, "cidr_block", "var.cidr_block", "enable_dns_hostnames", "true")
	vpc.main.block(`resource "aws_subnet" "private"`, "for_each", "var.private_subnets", "vpc_id", "aws_vpc.main.id", "cidr_block", "each.value")
	vpc.main.block(`resource "aws_internet_gateway" "main"`, "vpc_id", "aws_vpc.main.id")
	vpc.main.comment("NAT Gateway は enable_nat_gateway の環境だけ。時間課金なので dev と stg では作らない。")
	vpc.main.block(`resource "aws_nat_gateway" "main"`, "count", "var.enable_nat_gateway ? 1 : 0", "subnet_id", `aws_subnet.private["a"].id`)
	vpc.main.block(`resource "aws_route_table" "private"`, "vpc_id", "aws_vpc.main.id")
	vpc.main.block(`resource "aws_vpc_endpoint" "s3"`, "vpc_id", "aws_vpc.main.id", "service_name", q("com.amazonaws.ap-northeast-1.s3"))
	vpc.main.comment("フローログは全環境で取る。調査のときに必要になるため。")
	vpc.main.block(`resource "aws_flow_log" "main"`, "vpc_id", "aws_vpc.main.id", "traffic_type", q("ALL"), "log_destination_type", q("s3"))
	vpc.output("private_subnet_ids", "[for subnet in aws_subnet.private : subnet.id]")
	vpc.write(files)

	rds := awsModule("rds")
	rds.variable("subnet_ids", "list(string)", "", "")
	rds.variable("instance_class", "string", "", "")
	rds.variable("allocated_storage", "number", "", "20")
	rds.variable("backup_retention_period", "number", "自動バックアップの保持日数 (ADR 0005)", "1")
	rds.variable("deletion_protection", "bool", "削除保護 (ADR 0005)", "false")
	rds.main.block(`resource "aws_db_subnet_group" "main"`, "name", "var.name", "subnet_ids", "var.subnet_ids")
	rds.main.block(`resource "aws_db_parameter_group" "main"`, "name", "var.name", "family", q("postgres16"))
	rds.main.block(`resource "aws_kms_key" "rds"`, "description", q("RDS storage encryption"), "enable_key_rotation", "true")
	rds.main.comment("ADR 0005: 本番の注文データベースはスタックより長く残す。削除保護は本番で true。")
	rds.main.block(`resource "aws_db_instance" "orders"`, "identifier", `"${var.name}-orders"`, "engine", q("postgres"), "instance_class", "var.instance_class", "allocated_storage", "var.allocated_storage", "backup_retention_period", "var.backup_retention_period", "deletion_protection", "var.deletion_protection", "storage_encrypted", "true", "kms_key_id", "aws_kms_key.rds.arn", "db_subnet_group_name", "aws_db_subnet_group.main.name")
	rds.main.block(`resource "aws_cloudwatch_metric_alarm" "rds_cpu"`, "alarm_name", `"${var.name}-rds-cpu"`, "metric_name", q("CPUUtilization"), "threshold", "80")
	rds.write(files)

	ecs := awsModule("ecs")
	ecs.variable("subnet_ids", "list(string)", "", "")
	ecs.variable("desired_count", "number", "", "1")
	ecs.variable("max_count", "number", "", "2")
	ecs.variable("apps", "map(string)", "", `{ api = "api", worker = "worker" }`)
	ecs.main.block(`resource "aws_ecs_cluster" "main"`, "name", "var.name")
	ecs.main.block(`resource "aws_ecs_task_definition" "main"`, "for_each", "var.apps", "family", `"${var.name}-${each.key}"`, "cpu", q("512"), "memory", q("1024"))
	ecs.main.block(`resource "aws_ecs_service" "main"`, "for_each", "var.apps", "name", "each.key", "cluster", "aws_ecs_cluster.main.id", "task_definition", "aws_ecs_task_definition.main[each.key].arn", "desired_count", "var.desired_count")
	ecs.main.block(`resource "aws_lb" "main"`, "name", "var.name", "internal", "false", "load_balancer_type", q("application"), "subnets", "var.subnet_ids")
	ecs.main.block(`resource "aws_lb_target_group" "main"`, "name", "var.name", "port", "8080", "protocol", q("HTTP"))
	ecs.main.block(`resource "aws_lb_listener" "https"`, "load_balancer_arn", "aws_lb.main.arn", "port", "443", "protocol", q("HTTPS"))
	ecs.output("load_balancer_arn", "aws_lb.main.arn")
	ecs.write(files)

	s3 := awsModule("s3")
	s3.main.block(`resource "aws_s3_bucket" "uploads"`, "bucket", `"${var.name}-uploads"`)
	s3.main.block(`resource "aws_s3_bucket_versioning" "uploads"`, "bucket", "aws_s3_bucket.uploads.id")
	s3.main.comment("NFR-3: バケットは公開しない。4 つとも true にする。")
	s3.main.block(`resource "aws_s3_bucket_public_access_block" "uploads"`, "bucket", "aws_s3_bucket.uploads.id", "block_public_acls", "true", "block_public_policy", "true", "ignore_public_acls", "true", "restrict_public_buckets", "true")
	s3.main.block(`resource "aws_s3_bucket_lifecycle_configuration" "uploads"`, "bucket", "aws_s3_bucket.uploads.id", "#", " Uploads move to Glacier after 90 days.")
	s3.main.block(`resource "aws_s3_bucket_server_side_encryption_configuration" "uploads"`, "bucket", "aws_s3_bucket.uploads.id")
	s3.write(files)

	guardduty := awsModule("guardduty")
	guardduty.main.block(`resource "aws_guardduty_detector" "main"`, "enable", "true", "finding_publishing_frequency", q("FIFTEEN_MINUTES"))
	guardduty.main.block(`resource "aws_guardduty_filter" "known_scanners"`, "name", q("known-scanners"), "detector_id", "aws_guardduty_detector.main.id", "action", q("ARCHIVE"), "rank", "1")
	guardduty.write(files)

	waf := awsModule("waf")
	waf.variable("load_balancer_arn", "string", "", "")
	waf.main.block(`resource "aws_wafv2_web_acl" "main"`, "name", "var.name", "scope", q("REGIONAL"))
	waf.main.block(`resource "aws_wafv2_web_acl_association" "main"`, "resource_arn", "var.load_balancer_arn", "web_acl_arn", "aws_wafv2_web_acl.main.arn")
	waf.write(files)
}
