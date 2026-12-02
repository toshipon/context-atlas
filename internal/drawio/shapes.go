package drawio

import (
	"slices"
	"strings"
)

// The icons of a diagram are draw.io's own shape libraries, named in the style of a cell: the
// file holds a name such as `mxgraph.aws4.rds_instance` and no picture, and draw.io draws it
// from the library it ships (ADR 0019). Every name below was read from draw.io's sidebar
// definitions (jgraph/drawio, commit 44dc33fb, `Sidebar-AWS4.js`, `Sidebar-Azure2.js` and
// `Sidebar-GCP2.js`), with the colour the library gives it.

// awsIcon is a shape of the AWS library: a service icon (`resIcon`) or a resource icon.
type awsIcon struct {
	service bool
	fill    string
}

const (
	awsCompute     = "#ED7100"
	awsDatabase    = "#C925D1"
	awsStorage     = "#7AA116"
	awsNetwork     = "#8C4FFF"
	awsSecurity    = "#DD344C"
	awsIntegration = "#E7157B"
	awsGeneral     = "#232F3D"
)

var awsIcons = map[string]awsIcon{
	"vpc":                         {true, awsNetwork},
	"route_table":                 {false, awsNetwork},
	"internet_gateway":            {false, awsNetwork},
	"nat_gateway":                 {false, awsNetwork},
	"endpoints":                   {false, awsNetwork},
	"network_access_control_list": {false, awsNetwork},
	"application_load_balancer":   {false, awsNetwork},
	"hosted_zone":                 {false, awsNetwork},
	"route_53":                    {true, awsNetwork},
	"cloudfront":                  {true, awsNetwork},
	"generic_firewall":            {false, awsGeneral},
	"user":                        {false, awsGeneral},
	"general":                     {true, "#1E262E"},
	"elastic_ip_address":          {false, awsCompute},
	"instance2":                   {false, awsCompute},
	"auto_scaling2":               {false, awsCompute},
	"lambda_function":             {false, awsCompute},
	"elastic_load_balancing":      {true, awsCompute},
	"ecs":                         {true, awsCompute},
	"ecs_service":                 {false, awsCompute},
	"ecs_task":                    {false, awsCompute},
	"ecr":                         {true, awsCompute},
	"eks":                         {true, awsCompute},
	"rds_instance":                {false, awsDatabase},
	"rds":                         {true, awsDatabase},
	"aurora":                      {true, awsDatabase},
	"dynamodb":                    {true, awsDatabase},
	"elasticache":                 {true, awsDatabase},
	"bucket":                      {false, awsStorage},
	"s3":                          {true, awsStorage},
	"elastic_file_system":         {true, awsStorage},
	"role":                        {false, awsSecurity},
	"permissions":                 {false, awsSecurity},
	"data_encryption_key":         {false, awsSecurity},
	"secrets_manager":             {true, awsSecurity},
	"certificate_manager_3":       {true, awsSecurity},
	"cognito":                     {true, awsSecurity},
	"waf":                         {true, awsSecurity},
	"topic":                       {false, awsIntegration},
	"email_notification":          {false, awsIntegration},
	"queue":                       {false, awsIntegration},
	"eventbridge":                 {true, awsIntegration},
	"api_gateway":                 {true, awsIntegration},
	"step_functions":              {true, awsIntegration},
	"alarm":                       {false, awsIntegration},
	"cloudwatch_logs":             {false, awsIntegration},
	"parameter_store":             {false, awsIntegration},
	"cloudformation":              {true, awsIntegration},
	"kinesis_data_streams":        {true, awsNetwork},
}

// What each AWS resource type is drawn as, in Terraform and in a template. A data source is
// drawn as the resource it reads.
var awsResources = map[string]string{
	"aws_vpc": "vpc", "AWS::EC2::VPC": "vpc",
	"aws_subnet": "vpc", "AWS::EC2::Subnet": "vpc",
	"aws_security_group": "generic_firewall", "AWS::EC2::SecurityGroup": "generic_firewall",
	"aws_security_group_rule": "generic_firewall", "aws_vpc_security_group_ingress_rule": "generic_firewall",
	"aws_vpc_security_group_egress_rule": "generic_firewall",
	"AWS::EC2::SecurityGroupIngress":     "generic_firewall", "AWS::EC2::SecurityGroupEgress": "generic_firewall",
	"aws_network_acl": "network_access_control_list", "AWS::EC2::NetworkAcl": "network_access_control_list",
	"aws_route_table": "route_table", "AWS::EC2::RouteTable": "route_table",
	"aws_route_table_association": "route_table", "AWS::EC2::SubnetRouteTableAssociation": "route_table",
	"aws_route": "route_table", "AWS::EC2::Route": "route_table",
	"aws_internet_gateway": "internet_gateway", "AWS::EC2::InternetGateway": "internet_gateway",
	"aws_nat_gateway": "nat_gateway", "AWS::EC2::NatGateway": "nat_gateway",
	"aws_eip": "elastic_ip_address", "AWS::EC2::EIP": "elastic_ip_address",
	"aws_vpc_endpoint": "endpoints", "AWS::EC2::VPCEndpoint": "endpoints",
	"aws_instance": "instance2", "AWS::EC2::Instance": "instance2",
	"aws_autoscaling_group": "auto_scaling2", "AWS::AutoScaling::AutoScalingGroup": "auto_scaling2",
	"aws_lb": "application_load_balancer", "aws_alb": "application_load_balancer",
	"AWS::ElasticLoadBalancingV2::LoadBalancer": "application_load_balancer",
	"aws_lb_target_group":                       "elastic_load_balancing", "aws_alb_target_group": "elastic_load_balancing",
	"AWS::ElasticLoadBalancingV2::TargetGroup": "elastic_load_balancing",
	"aws_lb_target_group_attachment":           "elastic_load_balancing",
	"aws_lb_listener":                          "elastic_load_balancing", "AWS::ElasticLoadBalancingV2::Listener": "elastic_load_balancing",
	"aws_ecs_cluster": "ecs", "AWS::ECS::Cluster": "ecs",
	"aws_ecs_service": "ecs_service", "AWS::ECS::Service": "ecs_service",
	"aws_ecs_task_definition": "ecs_task", "AWS::ECS::TaskDefinition": "ecs_task",
	"aws_ecr_repository": "ecr", "AWS::ECR::Repository": "ecr",
	"aws_eks_cluster": "eks", "AWS::EKS::Cluster": "eks",
	"aws_lambda_function": "lambda_function", "AWS::Lambda::Function": "lambda_function",
	"AWS::Serverless::Function": "lambda_function",
	"aws_lambda_permission":     "permissions", "AWS::Lambda::Permission": "permissions",
	"aws_db_instance": "rds_instance", "AWS::RDS::DBInstance": "rds_instance",
	"aws_rds_cluster": "aurora", "AWS::RDS::DBCluster": "aurora",
	"aws_db_subnet_group": "rds", "AWS::RDS::DBSubnetGroup": "rds",
	"aws_db_parameter_group": "rds", "AWS::RDS::DBParameterGroup": "rds",
	"aws_dynamodb_table": "dynamodb", "AWS::DynamoDB::Table": "dynamodb",
	"aws_elasticache_cluster": "elasticache", "aws_elasticache_replication_group": "elasticache",
	"AWS::ElastiCache::CacheCluster": "elasticache", "AWS::ElastiCache::ReplicationGroup": "elasticache",
	"aws_s3_bucket": "bucket", "AWS::S3::Bucket": "bucket",
	"aws_s3_bucket_policy": "permissions", "AWS::S3::BucketPolicy": "permissions",
	"aws_efs_file_system": "elastic_file_system", "AWS::EFS::FileSystem": "elastic_file_system",
	"aws_iam_role": "role", "AWS::IAM::Role": "role",
	"aws_iam_user": "user", "AWS::IAM::User": "user",
	"aws_iam_policy": "permissions", "AWS::IAM::ManagedPolicy": "permissions",
	"aws_iam_role_policy": "permissions", "AWS::IAM::Policy": "permissions",
	"aws_iam_role_policy_attachment": "permissions", "aws_iam_policy_document": "permissions",
	"aws_kms_key": "data_encryption_key", "AWS::KMS::Key": "data_encryption_key",
	"aws_secretsmanager_secret": "secrets_manager", "AWS::SecretsManager::Secret": "secrets_manager",
	"aws_ssm_parameter": "parameter_store", "AWS::SSM::Parameter": "parameter_store",
	"aws_acm_certificate": "certificate_manager_3", "AWS::CertificateManager::Certificate": "certificate_manager_3",
	"aws_cognito_user_pool": "cognito", "AWS::Cognito::UserPool": "cognito",
	"aws_wafv2_web_acl": "waf", "AWS::WAFv2::WebACL": "waf",
	"aws_route53_zone": "hosted_zone", "AWS::Route53::HostedZone": "hosted_zone",
	"aws_route53_record": "route_53", "AWS::Route53::RecordSet": "route_53",
	"aws_cloudfront_distribution": "cloudfront", "AWS::CloudFront::Distribution": "cloudfront",
	"aws_api_gateway_rest_api": "api_gateway", "aws_apigatewayv2_api": "api_gateway",
	"AWS::ApiGateway::RestApi": "api_gateway", "AWS::ApiGatewayV2::Api": "api_gateway", "AWS::Serverless::Api": "api_gateway",
	"aws_sfn_state_machine": "step_functions", "AWS::StepFunctions::StateMachine": "step_functions",
	"aws_kinesis_stream": "kinesis_data_streams", "AWS::Kinesis::Stream": "kinesis_data_streams",
	"aws_sns_topic": "topic", "AWS::SNS::Topic": "topic",
	"aws_sns_topic_subscription": "email_notification", "AWS::SNS::Subscription": "email_notification",
	"aws_sqs_queue": "queue", "AWS::SQS::Queue": "queue",
	"aws_cloudwatch_event_rule": "eventbridge", "AWS::Events::Rule": "eventbridge",
	"aws_cloudwatch_metric_alarm": "alarm", "AWS::CloudWatch::Alarm": "alarm",
	"aws_cloudwatch_log_group": "cloudwatch_logs", "AWS::Logs::LogGroup": "cloudwatch_logs",
	"AWS::CloudFormation::Stack": "cloudformation",
}

// The settings of a bucket, each a resource of its own in Terraform, are drawn as the bucket's
// service.
var awsBucketSettings = []string{
	"aws_s3_bucket_versioning", "aws_s3_bucket_server_side_encryption_configuration",
	"aws_s3_bucket_public_access_block", "aws_s3_bucket_lifecycle_configuration", "aws_s3_bucket_ownership_controls",
	"aws_s3_bucket_logging", "aws_s3_bucket_notification", "aws_s3_bucket_cors_configuration", "aws_s3_bucket_acl",
}

// What each Azure resource type is drawn as: a picture of draw.io's Azure library, by its path
// under `img/lib/azure2/`.
var azureResources = map[string]string{
	"azurerm_resource_group":                            "general/Resource_Groups.svg",
	"azurerm_virtual_network":                           "networking/Virtual_Networks.svg",
	"azurerm_subnet":                                    "networking/Subnet.svg",
	"azurerm_network_security_group":                    "networking/Network_Security_Groups.svg",
	"azurerm_subnet_network_security_group_association": "networking/Network_Security_Groups.svg",
	"azurerm_network_interface":                         "networking/Network_Interfaces.svg",
	"azurerm_public_ip":                                 "networking/Public_IP_Addresses.svg",
	"azurerm_lb":                                        "networking/Load_Balancers.svg",
	"azurerm_application_gateway":                       "networking/Application_Gateways.svg",
	"azurerm_firewall":                                  "networking/Firewalls.svg",
	"azurerm_nat_gateway":                               "networking/NAT.svg",
	"azurerm_route_table":                               "networking/Route_Tables.svg",
	"azurerm_bastion_host":                              "networking/Bastions.svg",
	"azurerm_cdn_frontdoor_profile":                     "networking/Front_Doors.svg",
	"azurerm_private_endpoint":                          "networking/Private_Endpoint.svg",
	"azurerm_private_dns_zone":                          "networking/DNS_Zones.svg",
	"azurerm_private_dns_zone_virtual_network_link":     "networking/DNS_Zones.svg",
	"azurerm_dns_zone":                                  "networking/DNS_Zones.svg",
	"azurerm_key_vault":                                 "security/Key_Vaults.svg",
	"azurerm_key_vault_secret":                          "security/Key_Vaults.svg",
	"azurerm_key_vault_key":                             "security/Key_Vaults.svg",
	"azurerm_user_assigned_identity":                    "identity/Managed_Identities.svg",
	"azurerm_role_assignment":                           "identity/Custom_Azure_AD_Roles.svg",
	"azurerm_storage_account":                           "storage/Storage_Accounts.svg",
	"azurerm_log_analytics_workspace":                   "analytics/Log_Analytics_Workspaces.svg",
	"azurerm_application_insights":                      "management_governance/Application_Insights.svg",
	"azurerm_monitor_diagnostic_setting":                "management_governance/Diagnostics_Settings.svg",
	"azurerm_monitor_action_group":                      "management_governance/Alerts.svg",
	"azurerm_monitor_metric_alert":                      "management_governance/Alerts.svg",
	"azurerm_container_app":                             "other/Worker_Container_App.svg",
	"azurerm_container_app_environment":                 "other/Container_App_Environments.svg",
	"azurerm_container_group":                           "containers/Container_Instances.svg",
	"azurerm_container_registry":                        "containers/Container_Registries.svg",
	"azurerm_kubernetes_cluster":                        "containers/Kubernetes_Services.svg",
	"azurerm_linux_virtual_machine":                     "compute/Virtual_Machine.svg",
	"azurerm_windows_virtual_machine":                   "compute/Virtual_Machine.svg",
	"azurerm_virtual_machine":                           "compute/Virtual_Machine.svg",
	"azurerm_managed_disk":                              "compute/Disks.svg",
	"azurerm_service_plan":                              "app_services/App_Service_Plans.svg",
	"azurerm_linux_web_app":                             "app_services/App_Services.svg",
	"azurerm_windows_web_app":                           "app_services/App_Services.svg",
	"azurerm_linux_function_app":                        "compute/Function_Apps.svg",
	"azurerm_windows_function_app":                      "compute/Function_Apps.svg",
	"azurerm_mssql_server":                              "databases/SQL_Server.svg",
	"azurerm_mssql_database":                            "databases/SQL_Database.svg",
	"azurerm_postgresql_flexible_server":                "databases/Azure_Database_PostgreSQL_Server.svg",
	"azurerm_mysql_flexible_server":                     "databases/Azure_Database_MySQL_Server.svg",
	"azurerm_cosmosdb_account":                          "databases/Azure_Cosmos_DB.svg",
	"azurerm_redis_cache":                               "databases/Cache_Redis.svg",
	"azurerm_servicebus_namespace":                      "integration/Service_Bus.svg",
	"azurerm_eventhub_namespace":                        "analytics/Event_Hubs.svg",
	"azurerm_policy_definition":                         "management_governance/Policy.svg",
}

// What each Google Cloud resource type is drawn as. draw.io's GCP library holds the product
// icons as pictures inside its sidebar, not as named shapes, so only its general icons can be
// named: these are glyphs that fit the resource, not Google's product icons.
var gcpResources = map[string]string{
	"google_compute_instance":                "compute_engine_2",
	"google_compute_instance_template":       "compute_engine_2",
	"google_compute_instance_group_manager":  "compute_engine_2",
	"google_compute_network":                 "network",
	"google_compute_subnetwork":              "network",
	"google_compute_router":                  "network",
	"google_compute_router_nat":              "network",
	"google_compute_address":                 "network",
	"google_compute_global_address":          "network",
	"google_compute_firewall":                "cloud_security",
	"google_compute_vpn_gateway":             "vpn",
	"google_compute_ha_vpn_gateway":          "vpn",
	"google_compute_forwarding_rule":         "load_balancing",
	"google_compute_global_forwarding_rule":  "load_balancing",
	"google_compute_backend_service":         "load_balancing",
	"google_compute_url_map":                 "load_balancing",
	"google_container_cluster":               "servers_stacked",
	"google_container_node_pool":             "servers_stacked",
	"google_cloud_run_service":               "cloud_server",
	"google_cloud_run_v2_service":            "cloud_server",
	"google_cloudfunctions_function":         "cloud_server",
	"google_cloudfunctions2_function":        "cloud_server",
	"google_storage_bucket":                  "files",
	"google_sql_database_instance":           "database_2",
	"google_sql_database":                    "database_2",
	"google_spanner_instance":                "database_2",
	"google_bigquery_dataset":                "big_query",
	"google_bigquery_table":                  "big_query",
	"google_pubsub_topic":                    "cloud_messaging",
	"google_pubsub_subscription":             "cloud_messaging",
	"google_cloud_tasks_queue":               "task_queues_2",
	"google_kms_key_ring":                    "key",
	"google_kms_crypto_key":                  "key",
	"google_secret_manager_secret":           "key",
	"google_service_account":                 "people_security_management",
	"google_project_iam_member":              "lock",
	"google_project_iam_binding":             "lock",
	"google_artifact_registry_repository":    "repository",
	"google_monitoring_alert_policy":         "cloud_monitoring",
	"google_monitoring_notification_channel": "cloud_monitoring",
}

// A boundary is a resource that others are drawn inside: a network, a subnet of it, a group of
// resources. The deeper rank is the tighter boundary.
const (
	notABoundary = iota
	resourceGroup
	network
	subnet
)

var boundaries = map[string]int{
	"aws_vpc": network, "AWS::EC2::VPC": network,
	"aws_subnet": subnet, "AWS::EC2::Subnet": subnet,
	"azurerm_resource_group":    resourceGroup,
	"azurerm_virtual_network":   network,
	"azurerm_subnet":            subnet,
	"google_compute_network":    network,
	"google_compute_subnetwork": subnet,
}

// Providers, as a resource type names them.
const (
	providerAWS   = "aws"
	providerAzure = "azure"
	providerGCP   = "gcp"
)

// ProviderOf says which provider a resource type is of, or "" when it is of none of the three.
func ProviderOf(resourceType string) string {
	switch {
	case strings.HasPrefix(resourceType, "aws_"), strings.HasPrefix(resourceType, "AWS::"):
		return providerAWS
	case strings.HasPrefix(resourceType, "azurerm_"), strings.HasPrefix(resourceType, "azuread_"):
		return providerAzure
	case strings.HasPrefix(resourceType, "google_"):
		return providerGCP
	}
	return ""
}

// shape is how one entity is drawn.
type shape struct {
	style string
	// Whether the style is an icon of the resource type itself, not of its provider in general.
	mapped bool
	// What a boundary of this type is drawn as when something is inside it.
	container string
}

const leafLabel = "verticalLabelPosition=bottom;verticalAlign=top;align=center;html=0;fontSize=12;fontStyle=0;aspect=fixed;"

func awsStyle(name string) string {
	icon := awsIcons[name]
	if icon.service {
		return "sketch=0;outlineConnect=0;fontColor=#232F3E;gradientColor=none;fillColor=" + icon.fill +
			";strokeColor=#ffffff;dashed=0;" + leafLabel + "shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4." + name + ";"
	}
	return "sketch=0;outlineConnect=0;fontColor=#232F3E;gradientColor=none;fillColor=" + icon.fill +
		";strokeColor=none;dashed=0;" + leafLabel + "pointerEvents=1;shape=mxgraph.aws4." + name + ";"
}

func azureStyle(path string) string {
	return "image;" + leafLabel + "image=img/lib/azure2/" + path + ";"
}

func gcpStyle(name string) string {
	return "sketch=0;strokeColor=none;shadow=0;fillColor=#3B8DF1;" + leafLabel + "shape=mxgraph.gcp2." + name + ";"
}

const containerBase = "container=1;collapsible=0;html=0;whiteSpace=nowrap;verticalAlign=top;align=left;fontSize=12;"

// The groups of draw.io's AWS library for a VPC and a private subnet.
const (
	awsVPCGroup    = containerBase + "points=[];sketch=0;outlineConnect=0;gradientColor=none;fontStyle=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_vpc2;strokeColor=#8C4FFF;fillColor=none;spacingLeft=30;fontColor=#AAB7B8;dashed=0;"
	awsSubnetGroup = containerBase + "points=[];sketch=0;outlineConnect=0;gradientColor=none;fontStyle=0;shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_security_group;grStroke=0;strokeColor=#00A4A6;fillColor=#E6F6F7;spacingLeft=30;fontColor=#147EBA;dashed=0;"
)

// A box with the library's picture in its corner, for a boundary of a provider whose library
// has no group.
func pictureGroup(picture, colour string) string {
	return containerBase + "shape=label;image=" + picture + ";imageWidth=20;imageHeight=20;imageAlign=left;imageVerticalAlign=top;" +
		"spacingLeft=26;spacingTop=2;rounded=0;fillColor=none;strokeColor=" + colour + ";fontColor=" + colour + ";"
}

// shapeOf says how an entity whose source gives it the resource type is drawn. ok is false for
// a type of none of the providers.
func shapeOf(resourceType string) (shape, bool) {
	switch ProviderOf(resourceType) {
	case providerAWS:
		name, known := awsResources[resourceType]
		if slices.Contains(awsBucketSettings, resourceType) {
			name, known = "s3", true
		}
		found := shape{style: awsStyle("general")}
		if known {
			found = shape{style: awsStyle(name), mapped: true}
		}
		switch boundaries[resourceType] {
		case network:
			found.container = awsVPCGroup
		case subnet:
			found.container = awsSubnetGroup
		}
		return found, true
	case providerAzure:
		found := shape{style: azureStyle("general/All_Resources.svg")}
		if path, known := azureResources[resourceType]; known {
			found = shape{style: azureStyle(path), mapped: true}
			if boundaries[resourceType] != notABoundary {
				found.container = pictureGroup("img/lib/azure2/"+path, "#0078D4")
			}
		}
		return found, true
	case providerGCP:
		found := shape{style: gcpStyle("cloud")}
		if name, known := gcpResources[resourceType]; known {
			found = shape{style: gcpStyle(name), mapped: true}
		}
		if boundaries[resourceType] != notABoundary {
			found.container = containerBase + "rounded=0;fillColor=none;strokeColor=#3B8DF1;fontColor=#3B8DF1;spacingLeft=8;"
		}
		return found, true
	}
	return shape{}, false
}
