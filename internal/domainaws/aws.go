// Package domainaws is the AWS vocabulary: the entity and relationship types of the domain, and
// what they mean in Terraform and in CloudFormation templates. A resource is of the same type
// and stands in the same relationships whichever of the two it is written in.
package domainaws

import (
	"github.com/toshipon/context-atlas/internal/cloudformation"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/terraform"
)

// concept is one entity type of the domain, with the resource types that are of it: as the
// provider for Terraform names them, and as a template names them.
type concept struct {
	name, description   string
	group, shape, color string
	terraform           []string
	templates           []string
}

// The vocabulary is deliberately small: a resource of a type that is not listed here is still
// extracted, with the core type `resource`. A type is here because one of the relationships
// below starts or ends at it, or because a view of a project is drawn around it.
var concepts = []concept{
	{"db_instance", "A managed relational database instance", "Data", "hexagon", "#3b48cc",
		[]string{"aws_db_instance"}, []string{"AWS::RDS::DBInstance"}},
	{"ecs_service", "A container service", "Compute", "round-rectangle", "#d86613",
		[]string{"aws_ecs_service"}, []string{"AWS::ECS::Service"}},
	{"security_group", "A set of network access rules", "Network", "diamond", "#7aa116",
		[]string{"aws_security_group"}, []string{"AWS::EC2::SecurityGroup"}},
	{"security_group_rule", "One rule of a security group, declared on its own", "Network", "diamond", "#8fb33a",
		[]string{"aws_security_group_rule", "aws_vpc_security_group_ingress_rule", "aws_vpc_security_group_egress_rule"},
		[]string{"AWS::EC2::SecurityGroupIngress", "AWS::EC2::SecurityGroupEgress"}},
	{"subnet", "A range of addresses within a network", "Network", "round-rectangle", "#2f7d6d",
		[]string{"aws_subnet"}, []string{"AWS::EC2::Subnet"}},
	{"route_table", "The routes the traffic of a subnet follows", "Network", "rectangle", "#4f8f9f",
		[]string{"aws_route_table"}, []string{"AWS::EC2::RouteTable"}},
	{"lb_target_group", "The targets a load balancer sends requests to", "Compute", "ellipse", "#8c4fff",
		[]string{"aws_lb_target_group", "aws_alb_target_group"}, []string{"AWS::ElasticLoadBalancingV2::TargetGroup"}},
	{"db_subnet_group", "The subnets a database may run in", "Data", "rectangle", "#5565d8",
		[]string{"aws_db_subnet_group"}, []string{"AWS::RDS::DBSubnetGroup"}},
	{"db_parameter_group", "The settings of a database engine", "Data", "rectangle", "#6f7ee0",
		[]string{"aws_db_parameter_group"}, []string{"AWS::RDS::DBParameterGroup"}},
	{"s3_bucket", "A bucket of objects", "Data", "hexagon", "#3f8624",
		[]string{"aws_s3_bucket"}, []string{"AWS::S3::Bucket"}},
	{"s3_bucket_policy", "The policy that says who may reach a bucket", "Security", "diamond", "#5a9a3c",
		[]string{"aws_s3_bucket_policy"}, []string{"AWS::S3::BucketPolicy"}},
	{"lambda_function", "A function that runs on demand", "Compute", "round-rectangle", "#e07a1f",
		[]string{"aws_lambda_function"}, []string{"AWS::Lambda::Function", "AWS::Serverless::Function"}},
	{"lambda_permission", "A permission to invoke a function", "Security", "diamond", "#b0473f",
		[]string{"aws_lambda_permission"}, []string{"AWS::Lambda::Permission"}},
	{"iam_role", "A role that resources run as", "Security", "ellipse", "#c2362b",
		[]string{"aws_iam_role"}, []string{"AWS::IAM::Role"}},
	{"iam_policy", "A managed policy that grants permissions", "Security", "diamond", "#d6534a",
		[]string{"aws_iam_policy"}, []string{"AWS::IAM::ManagedPolicy"}},
	{"cloudwatch_alarm", "An alarm on a metric", "Monitoring", "diamond", "#c7307a",
		[]string{"aws_cloudwatch_metric_alarm"}, []string{"AWS::CloudWatch::Alarm"}},
	{"sns_topic", "A topic that notifications are published to", "Monitoring", "ellipse", "#d94f93",
		[]string{"aws_sns_topic"}, []string{"AWS::SNS::Topic"}},
}

// Definition is the AWS vocabulary.
func Definition() *core.DomainDefinition {
	definition := &core.DomainDefinition{
		ID:          "aws",
		Version:     "0.2.0",
		Description: "Amazon Web Services resources as declared in Terraform and in CloudFormation templates",
		RelationshipTypes: []core.RelationshipTypeDefinition{
			{Name: "aws:attached_to", Description: "A security group, a policy, a route table or a target is attached to the resource it is bound to"},
			{Name: "aws:applies_to", Description: "A rule, a policy, a permission or a setting applies to the resource it governs"},
			{Name: "aws:allows", Description: "A rule or a permission lets in what it names: a peer security group, or what may invoke"},
			{Name: "aws:runs_in", Description: "A database runs in the group of subnets it names"},
			{Name: "aws:configured_by", Description: "A database takes its settings from a parameter group"},
			{Name: "aws:runs_as", Description: "A function runs as the role it names"},
			{Name: "aws:monitors", Description: "An alarm watches the resource its dimensions name"},
			{Name: "aws:sends_to", Description: "An alarm sends its changes of state to a destination"},
		},
	}
	for _, one := range concepts {
		definition.EntityTypes = append(definition.EntityTypes, core.EntityTypeDefinition{
			Name: "aws:" + one.name, Extends: "resource", Description: one.description,
			Visualization: &core.VisualizationHint{Group: one.group, Shape: one.shape, Color: one.color},
		})
	}
	return definition
}

// What a reference means in Terraform beyond a dependency. A rule without FromOwner gives an
// edge from what is named to the resource that names it: the security group is attached to
// the instance. With FromOwner the edge starts at the resource that names: the alarm monitors
// its target.
var edgeRules = []terraform.EdgeRule{
	// A security group is attached to what names it.
	{OwnerType: "aws_db_instance", Attribute: "vpc_security_group_ids", TargetType: "aws_security_group", Relationship: "aws:attached_to"},
	{OwnerType: "aws_ecs_service", Attribute: "network_configuration.security_groups", TargetType: "aws_security_group", Relationship: "aws:attached_to"},
	{OwnerType: "aws_lambda_function", Attribute: "vpc_config.security_group_ids", TargetType: "aws_security_group", Relationship: "aws:attached_to"},
	// A service is attached to the target group that routes to it.
	{OwnerType: "aws_ecs_service", Attribute: "load_balancer.target_group_arn", TargetType: "aws_lb_target_group", Relationship: "aws:attached_to", FromOwner: true},
	// A rule declared on its own applies to its group and lets a peer group in; so does a
	// group for the peers its own rules name.
	{OwnerType: "aws_security_group_rule", Attribute: "security_group_id", TargetType: "aws_security_group", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "aws_security_group_rule", Attribute: "source_security_group_id", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "aws_vpc_security_group_ingress_rule", Attribute: "security_group_id", TargetType: "aws_security_group", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "aws_vpc_security_group_ingress_rule", Attribute: "referenced_security_group_id", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "aws_vpc_security_group_egress_rule", Attribute: "security_group_id", TargetType: "aws_security_group", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "aws_vpc_security_group_egress_rule", Attribute: "referenced_security_group_id", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "aws_security_group", Attribute: "ingress.security_groups", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "aws_security_group", Attribute: "egress.security_groups", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	// A database and where it runs and what configures it.
	{OwnerType: "aws_db_instance", Attribute: "db_subnet_group_name", TargetType: "aws_db_subnet_group", Relationship: "aws:runs_in", FromOwner: true},
	{OwnerType: "aws_db_instance", Attribute: "parameter_group_name", TargetType: "aws_db_parameter_group", Relationship: "aws:configured_by", FromOwner: true},
	// A function, the role it runs as, and who may invoke it.
	{OwnerType: "aws_lambda_function", Attribute: "role", TargetType: "aws_iam_role", Relationship: "aws:runs_as", FromOwner: true},
	{OwnerType: "aws_lambda_permission", Attribute: "function_name", TargetType: "aws_lambda_function", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "aws_lambda_permission", Attribute: "source_arn", Relationship: "aws:allows", FromOwner: true},
	// An alarm, what it watches and where it sends.
	{OwnerType: "aws_cloudwatch_metric_alarm", Attribute: "dimensions.*", Relationship: "aws:monitors", FromOwner: true},
	{OwnerType: "aws_cloudwatch_metric_alarm", Attribute: "alarm_actions", Relationship: "aws:sends_to", FromOwner: true},
	{OwnerType: "aws_cloudwatch_metric_alarm", Attribute: "ok_actions", Relationship: "aws:sends_to", FromOwner: true},
}

// The resources that hold one setting of a bucket each, since the provider split the bucket
// into them. Each applies to the bucket it names.
var bucketSettings = []string{
	"aws_s3_bucket_policy", "aws_s3_bucket_versioning", "aws_s3_bucket_server_side_encryption_configuration",
	"aws_s3_bucket_public_access_block", "aws_s3_bucket_lifecycle_configuration", "aws_s3_bucket_ownership_controls",
	"aws_s3_bucket_logging", "aws_s3_bucket_notification", "aws_s3_bucket_cors_configuration", "aws_s3_bucket_acl",
	"aws_s3_bucket_website_configuration", "aws_s3_bucket_replication_configuration", "aws_s3_bucket_object_lock_configuration",
}

// Resources that exist to join two others.
var joinRules = []terraform.JoinRule{
	{OwnerType: "aws_iam_role_policy_attachment", FromAttribute: "policy_arn", ToAttribute: "role", Relationship: "aws:attached_to"},
	{OwnerType: "aws_route_table_association", FromAttribute: "route_table_id", ToAttribute: "subnet_id", Relationship: "aws:attached_to"},
	{OwnerType: "aws_lb_target_group_attachment", FromAttribute: "target_id", ToAttribute: "target_group_arn", Relationship: "aws:attached_to"},
}

// Vocabulary is what the AWS domain adds to the reading of Terraform.
func Vocabulary() terraform.Vocabulary {
	entityTypes := map[string]string{}
	for _, one := range concepts {
		for _, resourceType := range one.terraform {
			entityTypes[resourceType] = "aws:" + one.name
		}
	}
	rules := append([]terraform.EdgeRule{}, edgeRules...)
	for _, setting := range bucketSettings {
		rules = append(rules, terraform.EdgeRule{OwnerType: setting, Attribute: "bucket", TargetType: "aws_s3_bucket", Relationship: "aws:applies_to", FromOwner: true})
	}
	return terraform.Vocabulary{EntityTypes: entityTypes, EdgeRules: rules, JoinRules: joinRules}
}

// The same relationships as a template writes them. A property is named by its path inside
// `Properties`, without the positions of a list.
var templateRules = []cloudformation.EdgeRule{
	{OwnerType: "AWS::RDS::DBInstance", Property: "VPCSecurityGroups", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
	{OwnerType: "AWS::ECS::Service", Property: "NetworkConfiguration.AwsvpcConfiguration.SecurityGroups", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
	{OwnerType: "AWS::Lambda::Function", Property: "VpcConfig.SecurityGroupIds", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
	{OwnerType: "AWS::Serverless::Function", Property: "VpcConfig.SecurityGroupIds", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
	{OwnerType: "AWS::ECS::Service", Property: "LoadBalancers.TargetGroupArn", TargetType: "AWS::ElasticLoadBalancingV2::TargetGroup", Relationship: "aws:attached_to", FromOwner: true},
	// A template attaches a policy from either side, and names the targets in the group.
	{OwnerType: "AWS::IAM::Role", Property: "ManagedPolicyArns", TargetType: "AWS::IAM::ManagedPolicy", Relationship: "aws:attached_to"},
	{OwnerType: "AWS::IAM::ManagedPolicy", Property: "Roles", TargetType: "AWS::IAM::Role", Relationship: "aws:attached_to", FromOwner: true},
	{OwnerType: "AWS::ElasticLoadBalancingV2::TargetGroup", Property: "Targets.Id", Relationship: "aws:attached_to"},

	{OwnerType: "AWS::EC2::SecurityGroupIngress", Property: "GroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "AWS::EC2::SecurityGroupIngress", Property: "SourceSecurityGroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "AWS::EC2::SecurityGroupEgress", Property: "GroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "AWS::EC2::SecurityGroupEgress", Property: "DestinationSecurityGroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "AWS::EC2::SecurityGroup", Property: "SecurityGroupIngress.SourceSecurityGroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:allows", FromOwner: true},
	{OwnerType: "AWS::EC2::SecurityGroup", Property: "SecurityGroupEgress.DestinationSecurityGroupId", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:allows", FromOwner: true},

	{OwnerType: "AWS::RDS::DBInstance", Property: "DBSubnetGroupName", TargetType: "AWS::RDS::DBSubnetGroup", Relationship: "aws:runs_in", FromOwner: true},
	{OwnerType: "AWS::RDS::DBInstance", Property: "DBParameterGroupName", TargetType: "AWS::RDS::DBParameterGroup", Relationship: "aws:configured_by", FromOwner: true},

	{OwnerType: "AWS::Lambda::Function", Property: "Role", TargetType: "AWS::IAM::Role", Relationship: "aws:runs_as", FromOwner: true},
	{OwnerType: "AWS::Serverless::Function", Property: "Role", TargetType: "AWS::IAM::Role", Relationship: "aws:runs_as", FromOwner: true},
	{OwnerType: "AWS::Lambda::Permission", Property: "FunctionName", Relationship: "aws:applies_to", FromOwner: true},
	{OwnerType: "AWS::Lambda::Permission", Property: "SourceArn", Relationship: "aws:allows", FromOwner: true},

	{OwnerType: "AWS::CloudWatch::Alarm", Property: "Dimensions.Value", Relationship: "aws:monitors", FromOwner: true},
	{OwnerType: "AWS::CloudWatch::Alarm", Property: "AlarmActions", Relationship: "aws:sends_to", FromOwner: true},
	{OwnerType: "AWS::CloudWatch::Alarm", Property: "OKActions", Relationship: "aws:sends_to", FromOwner: true},

	{OwnerType: "AWS::S3::BucketPolicy", Property: "Bucket", TargetType: "AWS::S3::Bucket", Relationship: "aws:applies_to", FromOwner: true},
}

var templateJoins = []cloudformation.JoinRule{
	{OwnerType: "AWS::EC2::SubnetRouteTableAssociation", FromProperty: "RouteTableId", ToProperty: "SubnetId", Relationship: "aws:attached_to"},
}

// Templates is what the AWS domain adds to the reading of CloudFormation templates.
func Templates() cloudformation.Vocabulary {
	entityTypes := map[string]string{}
	for _, one := range concepts {
		for _, resourceType := range one.templates {
			entityTypes[resourceType] = "aws:" + one.name
		}
	}
	return cloudformation.Vocabulary{EntityTypes: entityTypes, EdgeRules: templateRules, JoinRules: templateJoins}
}

// TerraformExtractor returns the Terraform extractor with the AWS vocabulary.
func TerraformExtractor() core.Extractor { return terraform.NewExtractor(Vocabulary()) }

// Domain is the AWS domain.
func Domain() core.DomainAdapter {
	return core.DomainAdapter{Definition: Definition(), Extractors: []core.Extractor{TerraformExtractor()}}
}

// Families says what a resource is for, by a prefix of its type in Terraform or in a template,
// for the diagram of components (ADR 0027). The longest prefix that matches wins; a type no
// prefix names is `other`.
func Families() map[string]string {
	return map[string]string{
		"aws_cloudfront_": "edge", "AWS::CloudFront::": "edge",
		"aws_route53": "edge", "AWS::Route53": "edge",
		"aws_wafv2_": "edge", "AWS::WAFv2::": "edge",
		"aws_api_gateway": "edge", "aws_apigatewayv2_": "edge", "AWS::ApiGateway": "edge", "AWS::Serverless::Api": "edge",
		"aws_lb": "edge", "aws_alb": "edge", "AWS::ElasticLoadBalancingV2::": "edge",
		"aws_vpc": "networking", "AWS::EC2::VPC": "networking",
		"aws_subnet": "networking", "AWS::EC2::Subnet": "networking",
		"aws_route": "networking", "AWS::EC2::Route": "networking",
		"aws_internet_gateway": "networking", "AWS::EC2::InternetGateway": "networking",
		"aws_nat_gateway": "networking", "AWS::EC2::NatGateway": "networking",
		"aws_eip": "networking", "AWS::EC2::EIP": "networking",
		"aws_security_group": "networking", "aws_vpc_security_group": "networking", "AWS::EC2::SecurityGroup": "networking",
		"aws_network_": "networking", "AWS::EC2::Network": "networking",
		"aws_instance": "compute", "AWS::EC2::Instance": "compute",
		"aws_launch_template": "compute", "aws_autoscaling_": "compute", "AWS::AutoScaling::": "compute",
		"aws_lambda_": "compute", "AWS::Lambda::": "compute", "AWS::Serverless::Function": "compute",
		"aws_ecs_": "containers", "AWS::ECS::": "containers",
		"aws_ecr_": "containers", "AWS::ECR::": "containers",
		"aws_eks_": "containers", "AWS::EKS::": "containers",
		"aws_sqs_": "messaging", "AWS::SQS::": "messaging",
		"aws_sns_": "messaging", "AWS::SNS::": "messaging",
		"aws_kinesis_": "messaging", "AWS::Kinesis::": "messaging",
		"aws_cloudwatch_event_": "messaging", "AWS::Events::": "messaging",
		"aws_sfn_": "messaging", "AWS::StepFunctions::": "messaging",
		"aws_db_": "database", "aws_rds_": "database", "AWS::RDS::": "database",
		"aws_dynamodb_": "database", "AWS::DynamoDB::": "database", "AWS::Serverless::SimpleTable": "database",
		"aws_elasticache_": "database", "AWS::ElastiCache::": "database",
		"aws_s3_": "storage", "AWS::S3::": "storage",
		"aws_efs_": "storage", "AWS::EFS::": "storage",
		"aws_secretsmanager_": "secrets", "AWS::SecretsManager::": "secrets",
		"aws_kms_": "secrets", "AWS::KMS::": "secrets",
		"aws_ssm_parameter": "secrets", "AWS::SSM::Parameter": "secrets",
		"aws_iam_": "identity", "AWS::IAM::": "identity",
		"aws_cognito_": "identity", "AWS::Cognito::": "identity",
		"aws_cloudwatch_": "monitoring", "AWS::CloudWatch::": "monitoring", "AWS::Logs::": "monitoring",
		"aws_cloudtrail": "monitoring", "AWS::CloudTrail::": "monitoring",
		"aws_organizations_": "management",
		"aws_budgets_":       "cost", "AWS::Budgets::": "cost", "aws_ce_": "cost", "AWS::CE::": "cost",
	}
}

// Roles says what part a resource plays in a system as a reader draws it (ADR 0039), by a prefix
// of its type, as the Azure vocabulary does. An empty role is not drawn.
func Roles() map[string]string {
	return map[string]string{
		"aws_cloudfront_": "edge", "AWS::CloudFront::": "edge",
		"aws_wafv2_": "edge", "AWS::WAFv2::": "edge",
		"aws_route53": "edge", "AWS::Route53": "edge",
		"aws_api_gateway": "gateway", "aws_apigatewayv2_": "gateway", "AWS::ApiGateway": "gateway", "AWS::ApiGatewayV2": "gateway", "AWS::Serverless::Api": "gateway",
		"aws_lb": "gateway", "aws_alb": "gateway", "AWS::ElasticLoadBalancingV2::": "gateway",
		"aws_lambda_function": "app", "AWS::Lambda::Function": "app", "AWS::Serverless::Function": "app",
		"aws_ecs_service": "app", "AWS::ECS::Service": "app", "aws_ecs_task_definition": "", "AWS::ECS::TaskDefinition": "", "aws_ecs_cluster": "", "AWS::ECS::Cluster": "",
		"aws_instance": "app", "AWS::EC2::Instance": "app",
		"aws_eks_": "app", "AWS::EKS::": "app",
		"aws_sfn_": "job", "AWS::StepFunctions::": "job", "aws_batch_": "job", "AWS::Batch::": "job",
		"aws_sqs_": "messaging", "AWS::SQS::": "messaging",
		"aws_sns_": "messaging", "AWS::SNS::": "messaging",
		"aws_kinesis_": "messaging", "AWS::Kinesis::": "messaging",
		"aws_cloudwatch_event_": "messaging", "AWS::Events::": "messaging",
		"aws_db_": "database", "aws_rds_": "database", "AWS::RDS::": "database",
		"aws_dynamodb_": "database", "AWS::DynamoDB::": "database", "AWS::Serverless::SimpleTable": "database",
		"aws_elasticache_": "cache", "AWS::ElastiCache::": "cache",
		"aws_s3_": "storage", "AWS::S3::": "storage", "aws_efs_": "storage", "AWS::EFS::": "storage",
		"aws_secretsmanager_": "secrets", "AWS::SecretsManager::": "secrets", "aws_kms_": "secrets", "AWS::KMS::": "secrets", "aws_ssm_parameter": "secrets", "AWS::SSM::Parameter": "secrets",
		"aws_iam_": "identity", "AWS::IAM::": "identity", "aws_cognito_": "identity", "AWS::Cognito::": "identity",
		"aws_cloudwatch_": "monitoring", "AWS::CloudWatch::": "monitoring", "AWS::Logs::": "monitoring", "aws_cloudtrail": "monitoring", "AWS::CloudTrail::": "monitoring",
		"aws_vpc": "networking", "AWS::EC2::VPC": "networking", "aws_subnet": "networking", "AWS::EC2::Subnet": "networking",
		"aws_security_group": "networking", "AWS::EC2::SecurityGroup": "networking", "aws_route": "networking", "aws_nat_gateway": "networking", "aws_internet_gateway": "networking",
	}
}
