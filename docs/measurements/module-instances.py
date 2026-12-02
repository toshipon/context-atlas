# Writes the Terraform of examples/synthetic-module-instances-project/source (ADR 0028):
#   python3 docs/measurements/module-instances.py examples/synthetic-module-instances-project/source
# The documents under source/docs and the ground truth are written by hand.
import os, sys
out = sys.argv[1]
BANNER = "# Synthetic fixture. Not a deployable configuration. Every value is invented.\n\n"

# module -> (resources [(type, name, [attrs])], variables, outputs {name: expr})
M = {
 "action_group": ([("azurerm_monitor_action_group","main",[("name","var.name"),("resource_group_name","var.resource_group_name"),("short_name","var.short_name")])], ["name","resource_group_name","short_name"], {"id":"azurerm_monitor_action_group.main.id"}),
 "metric_alert": ([("azurerm_monitor_metric_alert","main",[("name","var.name"),("resource_group_name","var.resource_group_name"),("scopes","[var.scope_id]"),("severity","var.severity")]),
                   ("azurerm_monitor_metric_alert","warning",[("name","\"${var.name}-warning\""),("resource_group_name","var.resource_group_name"),("scopes","[var.scope_id]"),("severity","3")])], ["name","resource_group_name","scope_id","severity","action_group_id"], {}),
 "log_analytics": ([("azurerm_log_analytics_workspace","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("retention_in_days","var.retention_in_days")]),
                    ("azurerm_application_insights","main",[("name","\"${var.name}-appi\""),("location","var.location"),("resource_group_name","var.resource_group_name"),("workspace_id","azurerm_log_analytics_workspace.main.id"),("application_type","\"web\"")])], ["name","location","resource_group_name","retention_in_days"], {"workspace_id":"azurerm_log_analytics_workspace.main.id"}),
 "diagnostic_setting": ([("azurerm_monitor_diagnostic_setting","main",[("name","var.name"),("target_resource_id","var.target_resource_id"),("log_analytics_workspace_id","var.workspace_id")])], ["name","target_resource_id","workspace_id"], {}),
 "network": ([("azurerm_virtual_network","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("address_space","var.address_space")]),
              ("azurerm_subnet","apps",[("name","\"apps\""),("resource_group_name","var.resource_group_name"),("virtual_network_name","azurerm_virtual_network.main.name")]),
              ("azurerm_subnet","data",[("name","\"data\""),("resource_group_name","var.resource_group_name"),("virtual_network_name","azurerm_virtual_network.main.name")]),
              ("azurerm_subnet","endpoints",[("name","\"endpoints\""),("resource_group_name","var.resource_group_name"),("virtual_network_name","azurerm_virtual_network.main.name")])], ["name","location","resource_group_name","address_space"], {"vnet_id":"azurerm_virtual_network.main.id","apps_subnet_id":"azurerm_subnet.apps.id","data_subnet_id":"azurerm_subnet.data.id","endpoints_subnet_id":"azurerm_subnet.endpoints.id"}),
 "networking": ([("azurerm_network_security_group","apps",[("name","\"${var.name}-nsg\""),("location","var.location"),("resource_group_name","var.resource_group_name")]),
                 ("azurerm_network_security_rule","https",[("name","\"allow-https\""),("priority","100"),("direction","\"Inbound\""),("access","\"Allow\""),("protocol","\"Tcp\""),("network_security_group_name","azurerm_network_security_group.apps.name"),("resource_group_name","var.resource_group_name")]),
                 ("azurerm_subnet_network_security_group_association","apps",[("subnet_id","var.subnet_id"),("network_security_group_id","azurerm_network_security_group.apps.id")])], ["name","location","resource_group_name","subnet_id"], {}),
 "route_table": ([("azurerm_route_table","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name")]),
                  ("azurerm_route","default",[("name","\"default\""),("resource_group_name","var.resource_group_name"),("route_table_name","azurerm_route_table.main.name"),("address_prefix","\"0.0.0.0/0\""),("next_hop_type","\"Internet\"")]),
                  ("azurerm_subnet_route_table_association","main",[("subnet_id","var.subnet_id"),("route_table_id","azurerm_route_table.main.id")])], ["name","location","resource_group_name","subnet_id"], {}),
 "private_endpoint": ([("azurerm_private_endpoint","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("subnet_id","var.subnet_id"),("target_resource_id","var.target_resource_id")]),
                       ("azurerm_private_dns_zone_virtual_network_link","main",[("name","\"${var.name}-link\""),("resource_group_name","var.resource_group_name"),("virtual_network_id","var.vnet_id")])], ["name","location","resource_group_name","subnet_id","target_resource_id","vnet_id"], {}),
 "nat_gateway": ([("azurerm_public_ip","nat",[("name","\"${var.name}-pip\""),("location","var.location"),("resource_group_name","var.resource_group_name"),("allocation_method","\"Static\"")]),
                  ("azurerm_nat_gateway","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name")]),
                  ("azurerm_nat_gateway_public_ip_association","main",[("nat_gateway_id","azurerm_nat_gateway.main.id"),("public_ip_address_id","azurerm_public_ip.nat.id")])], ["name","location","resource_group_name"], {}),
 "storage_account": ([("azurerm_storage_account","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("account_tier","\"Standard\""),("account_replication_type","var.replication")]),
                      ("azurerm_storage_container","main",[("name","var.container_name"),("storage_account_id","azurerm_storage_account.main.id")])], ["name","location","resource_group_name","replication","container_name"], {"id":"azurerm_storage_account.main.id"}),
 "key_vault": ([("azurerm_key_vault","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("sku_name","\"standard\""),("tenant_id","var.tenant_id"),("purge_protection_enabled","var.purge_protection")])], ["name","location","resource_group_name","tenant_id","purge_protection"], {"id":"azurerm_key_vault.main.id"}),
 "key_vault_secret": ([("azurerm_key_vault_secret","connection",[("name","\"${var.name}-connection\""),("key_vault_id","var.key_vault_id"),("value","var.connection_reference")]),
                       ("azurerm_key_vault_secret","api_key",[("name","\"${var.name}-api-key\""),("key_vault_id","var.key_vault_id"),("value","var.api_key_reference")])], ["name","key_vault_id","connection_reference","api_key_reference"], {}),
 "managed_identity": ([("azurerm_user_assigned_identity","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name")])], ["name","location","resource_group_name"], {"id":"azurerm_user_assigned_identity.main.id","principal_id":"azurerm_user_assigned_identity.main.principal_id"}),
 "role_assignment": ([("azurerm_role_assignment","reader",[("scope","var.scope_id"),("role_definition_name","var.reader_role"),("principal_id","var.principal_id")]),
                      ("azurerm_role_assignment","writer",[("scope","var.scope_id"),("role_definition_name","var.writer_role"),("principal_id","var.principal_id")])], ["scope_id","reader_role","writer_role","principal_id"], {}),
 "postgresql": ([("azurerm_postgresql_flexible_server","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("sku_name","var.sku_name"),("delegated_subnet_id","var.subnet_id")]),
                 ("azurerm_postgresql_flexible_server_database","app",[("name","\"app\""),("server_id","azurerm_postgresql_flexible_server.main.id")]),
                 ("azurerm_postgresql_flexible_server_firewall_rule","none",[("name","\"deny-public\""),("server_id","azurerm_postgresql_flexible_server.main.id"),("start_ip_address","\"0.0.0.0\""),("end_ip_address","\"0.0.0.0\"")])], ["name","location","resource_group_name","sku_name","subnet_id"], {"id":"azurerm_postgresql_flexible_server.main.id"}),
 "redis_cache": ([("azurerm_redis_cache","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("capacity","var.capacity"),("family","\"C\""),("sku_name","\"Standard\"")])], ["name","location","resource_group_name","capacity"], {"id":"azurerm_redis_cache.main.id"}),
 "cosmosdb": ([("azurerm_cosmosdb_account","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("offer_type","\"Standard\"")]),
               ("azurerm_cosmosdb_sql_database","main",[("name","\"events\""),("resource_group_name","var.resource_group_name"),("account_name","azurerm_cosmosdb_account.main.name")])], ["name","location","resource_group_name"], {"id":"azurerm_cosmosdb_account.main.id"}),
 "container_app": ([("azurerm_container_app_environment","main",[("name","\"${var.name}-env\""),("location","var.location"),("resource_group_name","var.resource_group_name"),("log_analytics_workspace_id","var.workspace_id"),("infrastructure_subnet_id","var.subnet_id")]),
                    ("azurerm_container_app","main",[("name","var.name"),("container_app_environment_id","azurerm_container_app_environment.main.id"),("resource_group_name","var.resource_group_name"),("revision_mode","\"Single\"")])], ["name","location","resource_group_name","workspace_id","subnet_id","identity_id","registry_id"], {"id":"azurerm_container_app.main.id"}),
 "container_registry": ([("azurerm_container_registry","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("sku","\"Premium\"")])], ["name","location","resource_group_name"], {"id":"azurerm_container_registry.main.id"}),
 "app_service": ([("azurerm_service_plan","main",[("name","\"${var.name}-plan\""),("location","var.location"),("resource_group_name","var.resource_group_name"),("os_type","\"Linux\""),("sku_name","var.sku_name")]),
                  ("azurerm_linux_web_app","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("service_plan_id","azurerm_service_plan.main.id"),("virtual_network_subnet_id","var.subnet_id")])], ["name","location","resource_group_name","sku_name","subnet_id","identity_id"], {"id":"azurerm_linux_web_app.main.id"}),
 "function_app": ([("azurerm_service_plan","main",[("name","\"${var.name}-plan\""),("location","var.location"),("resource_group_name","var.resource_group_name"),("os_type","\"Linux\""),("sku_name","\"Y1\"")]),
                   ("azurerm_linux_function_app","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("service_plan_id","azurerm_service_plan.main.id"),("storage_account_name","var.storage_account_name")])], ["name","location","resource_group_name","storage_account_name","queue_id"], {"id":"azurerm_linux_function_app.main.id"}),
 "logic_app": ([("azurerm_logic_app_workflow","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name")])], ["name","location","resource_group_name","identity_id"], {"id":"azurerm_logic_app_workflow.main.id"}),
 "servicebus": ([("azurerm_servicebus_namespace","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name"),("sku","var.sku")]),
                 ("azurerm_servicebus_queue","orders",[("name","\"orders\""),("namespace_id","azurerm_servicebus_namespace.main.id")]),
                 ("azurerm_servicebus_queue","notices",[("name","\"notices\""),("namespace_id","azurerm_servicebus_namespace.main.id")])], ["name","location","resource_group_name","sku"], {"id":"azurerm_servicebus_namespace.main.id","orders_queue_id":"azurerm_servicebus_queue.orders.id"}),
 "eventgrid_topic": ([("azurerm_eventgrid_topic","main",[("name","var.name"),("location","var.location"),("resource_group_name","var.resource_group_name")]),
                      ("azurerm_eventgrid_event_subscription","main",[("name","\"${var.name}-to-function\""),("scope","azurerm_eventgrid_topic.main.id"),("azure_function_endpoint","var.function_id")])], ["name","location","resource_group_name","function_id"], {}),
 "frontdoor": ([("azurerm_cdn_frontdoor_profile","main",[("name","var.name"),("resource_group_name","var.resource_group_name"),("sku_name","\"Premium_AzureFrontDoor\"")]),
                ("azurerm_cdn_frontdoor_endpoint","main",[("name","\"${var.name}-ep\""),("cdn_frontdoor_profile_id","azurerm_cdn_frontdoor_profile.main.id")]),
                ("azurerm_cdn_frontdoor_origin_group","main",[("name","\"apps\""),("cdn_frontdoor_profile_id","azurerm_cdn_frontdoor_profile.main.id")]),
                ("azurerm_cdn_frontdoor_origin","main",[("name","\"portal\""),("cdn_frontdoor_origin_group_id","azurerm_cdn_frontdoor_origin_group.main.id"),("host_name","var.origin_host_name")]),
                ("azurerm_cdn_frontdoor_route","main",[("name","\"default\""),("cdn_frontdoor_endpoint_id","azurerm_cdn_frontdoor_endpoint.main.id"),("cdn_frontdoor_origin_group_id","azurerm_cdn_frontdoor_origin_group.main.id")])], ["name","resource_group_name","origin_host_name"], {"profile_id":"azurerm_cdn_frontdoor_profile.main.id"}),
 "frontdoor_waf_policy": ([("azurerm_cdn_frontdoor_firewall_policy","main",[("name","var.name"),("resource_group_name","var.resource_group_name"),("sku_name","\"Premium_AzureFrontDoor\""),("mode","var.mode")]),
                           ("azurerm_cdn_frontdoor_security_policy","main",[("name","\"${var.name}-security\""),("cdn_frontdoor_profile_id","var.profile_id")])], ["name","resource_group_name","mode","profile_id"], {}),
 "dns_zone": ([("azurerm_dns_zone","main",[("name","var.zone_name"),("resource_group_name","var.resource_group_name")]),
               ("azurerm_dns_cname_record","portal",[("name","\"portal\""),("zone_name","azurerm_dns_zone.main.name"),("resource_group_name","var.resource_group_name"),("ttl","300"),("record","var.target")])], ["zone_name","resource_group_name","target"], {}),
 "cost_budget": ([("azurerm_consumption_budget_resource_group","main",[("name","var.name"),("resource_group_id","var.resource_group_id"),("amount","var.amount"),("time_grain","\"Monthly\"")])], ["name","resource_group_id","amount","action_group_id"], {}),
 "cost_management_budget": ([("azurerm_consumption_budget_subscription","main",[("name","var.name"),("subscription_id","var.subscription_id"),("amount","var.amount"),("time_grain","\"Monthly\"")])], ["name","subscription_id","amount","action_group_id"], {}),
 "cost_anomaly_alert": ([("azurerm_cost_anomaly_alert","main",[("name","var.name"),("display_name","var.display_name"),("email_subject","var.email_subject"),("email_addresses","var.email_addresses")])], ["name","display_name","email_subject","email_addresses"], {}),
 "policy_assignment": ([("azurerm_resource_group_policy_assignment","main",[("name","var.name"),("resource_group_id","var.resource_group_id"),("policy_definition_id","var.policy_definition_id")])], ["name","resource_group_id","policy_definition_id"], {}),
}

C = "local.name_prefix"
RG = "azurerm_resource_group.main.name"
LOC = "var.location"
# call name -> (module, inputs [(name, expr)], environments)
ALL = ("dev","stg","prod")
CALLS = [
 ("action_group_critical","action_group",[("name","\"${local.name_prefix}-ag-critical\""),("resource_group_name",RG),("short_name","\"critical\"")],ALL),
 ("action_group_dev_team_warning","action_group",[("name","\"${local.name_prefix}-ag-dev-warning\""),("resource_group_name",RG),("short_name","\"devwarn\"")],ALL),
 ("action_group_ops_info","action_group",[("name","\"${local.name_prefix}-ag-ops-info\""),("resource_group_name",RG),("short_name","\"opsinfo\"")],("stg","prod")),
 ("metric_alert_app_5xx","metric_alert",[("name","\"${local.name_prefix}-app-5xx\""),("resource_group_name",RG),("scope_id","module.container_app_api.id"),("severity","1"),("action_group_id","module.action_group_critical.id")],ALL),
 ("metric_alert_db_cpu","metric_alert",[("name","\"${local.name_prefix}-db-cpu\""),("resource_group_name",RG),("scope_id","module.postgresql.id"),("severity","2"),("action_group_id","module.action_group_dev_team_warning.id")],("stg","prod")),
 ("log_analytics","log_analytics",[("name","\"${local.name_prefix}-law\""),("location",LOC),("resource_group_name",RG),("retention_in_days","var.log_retention_days")],ALL),
 ("diagnostic_setting_key_vault","diagnostic_setting",[("name","\"diag-key-vault\""),("target_resource_id","module.key_vault.id"),("workspace_id","module.log_analytics.workspace_id")],ALL),
 ("diagnostic_setting_storage","diagnostic_setting",[("name","\"diag-storage\""),("target_resource_id","module.storage_account.id"),("workspace_id","module.log_analytics.workspace_id")],("stg","prod")),
 ("network","network",[("name","\"${local.name_prefix}-vnet\""),("location",LOC),("resource_group_name",RG),("address_space","var.address_space")],ALL),
 ("networking","networking",[("name",C),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.apps_subnet_id")],ALL),
 ("route_table_containers","route_table",[("name","\"${local.name_prefix}-rt-containers\""),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.apps_subnet_id")],ALL),
 ("route_table_logic_app","route_table",[("name","\"${local.name_prefix}-rt-logic-app\""),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.data_subnet_id")],("stg","prod")),
 ("private_endpoint_key_vault","private_endpoint",[("name","\"pe-key-vault\""),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.endpoints_subnet_id"),("target_resource_id","module.key_vault.id"),("vnet_id","module.network.vnet_id")],ALL),
 ("private_endpoint_storage","private_endpoint",[("name","\"pe-storage\""),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.endpoints_subnet_id"),("target_resource_id","module.storage_account.id"),("vnet_id","module.network.vnet_id")],("stg","prod")),
 ("private_endpoint_postgresql","private_endpoint",[("name","\"pe-postgresql\""),("location",LOC),("resource_group_name",RG),("subnet_id","module.network.endpoints_subnet_id"),("target_resource_id","module.postgresql.id"),("vnet_id","module.network.vnet_id")],("prod",)),
 ("nat_gateway","nat_gateway",[("name","\"${local.name_prefix}-nat\""),("location",LOC),("resource_group_name",RG)],("prod",)),
 ("storage_account","storage_account",[("name","\"st${var.short_prefix}main\""),("location",LOC),("resource_group_name",RG),("replication","var.storage_replication"),("container_name","\"uploads\"")],ALL),
 ("storage_account_admin_spa","storage_account",[("name","\"st${var.short_prefix}adminspa\""),("location",LOC),("resource_group_name",RG),("replication","\"LRS\""),("container_name","\"$web\"")],ALL),
 ("storage_account_flowlogs","storage_account",[("name","\"st${var.short_prefix}flowlogs\""),("location",LOC),("resource_group_name",RG),("replication","\"LRS\""),("container_name","\"flowlogs\"")],("stg","prod")),
 ("key_vault","key_vault",[("name","\"kv-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG),("tenant_id","var.tenant_id"),("purge_protection","var.purge_protection")],ALL),
 ("key_vault_secret_app","key_vault_secret",[("name","\"app\""),("key_vault_id","module.key_vault.id"),("connection_reference","var.connection_reference"),("api_key_reference","var.api_key_reference")],ALL),
 ("managed_identity_app","managed_identity",[("name","\"id-${local.name_prefix}-app\""),("location",LOC),("resource_group_name",RG)],ALL),
 ("managed_identity_logic_app","managed_identity",[("name","\"id-${local.name_prefix}-logic-app\""),("location",LOC),("resource_group_name",RG)],("stg","prod")),
 ("role_assignment_app","role_assignment",[("scope_id","module.key_vault.id"),("reader_role","\"Key Vault Secrets User\""),("writer_role","\"Storage Blob Data Contributor\""),("principal_id","module.managed_identity_app.principal_id")],ALL),
 ("role_assignment_admin","role_assignment",[("scope_id","module.storage_account_admin_spa.id"),("reader_role","\"Reader\""),("writer_role","\"Storage Blob Data Contributor\""),("principal_id","var.admin_group_object_id")],("stg","prod")),
 ("postgresql","postgresql",[("name","\"psql-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG),("sku_name","var.db_sku"),("subnet_id","module.network.data_subnet_id")],ALL),
 ("redis_cache","redis_cache",[("name","\"redis-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG),("capacity","var.redis_capacity")],ALL),
 ("cosmosdb","cosmosdb",[("name","\"cosmos-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG)],("prod",)),
 ("container_app_api","container_app",[("name","\"ca-${local.name_prefix}-api\""),("location",LOC),("resource_group_name",RG),("workspace_id","module.log_analytics.workspace_id"),("subnet_id","module.network.apps_subnet_id"),("identity_id","module.managed_identity_app.id"),("registry_id","module.container_registry.id")],ALL),
 ("container_app_worker","container_app",[("name","\"ca-${local.name_prefix}-worker\""),("location",LOC),("resource_group_name",RG),("workspace_id","module.log_analytics.workspace_id"),("subnet_id","module.network.apps_subnet_id"),("identity_id","module.managed_identity_app.id"),("registry_id","module.container_registry.id")],ALL),
 ("container_registry","container_registry",[("name","\"cr${var.short_prefix}\""),("location",LOC),("resource_group_name",RG)],ALL),
 ("app_service_admin_spa","app_service",[("name","\"app-${local.name_prefix}-admin\""),("location",LOC),("resource_group_name",RG),("sku_name","\"B1\""),("subnet_id","module.network.apps_subnet_id"),("identity_id","module.managed_identity_app.id")],ALL),
 ("app_service_portal","app_service",[("name","\"app-${local.name_prefix}-portal\""),("location",LOC),("resource_group_name",RG),("sku_name","var.portal_sku"),("subnet_id","module.network.apps_subnet_id"),("identity_id","module.managed_identity_app.id")],("stg","prod")),
 ("function_app_batch","function_app",[("name","\"func-${local.name_prefix}-batch\""),("location",LOC),("resource_group_name",RG),("storage_account_name","\"st${var.short_prefix}main\""),("queue_id","module.servicebus.orders_queue_id")],ALL),
 ("logic_app_notify","logic_app",[("name","\"logic-${local.name_prefix}-notify\""),("location",LOC),("resource_group_name",RG),("identity_id","module.managed_identity_app.id")],("stg","prod")),
 ("servicebus","servicebus",[("name","\"sb-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG),("sku","var.servicebus_sku")],ALL),
 ("eventgrid_topic","eventgrid_topic",[("name","\"evgt-${local.name_prefix}\""),("location",LOC),("resource_group_name",RG),("function_id","module.function_app_batch.id")],("stg","prod")),
 ("frontdoor","frontdoor",[("name","\"afd-${local.name_prefix}\""),("resource_group_name",RG),("origin_host_name","\"app-${local.name_prefix}-portal.example.invalid\"")],("stg","prod")),
 ("frontdoor_waf_policy","frontdoor_waf_policy",[("name","\"waf${var.short_prefix}\""),("resource_group_name",RG),("mode","\"Prevention\""),("profile_id","module.frontdoor.profile_id")],("prod",)),
 ("dns_zone","dns_zone",[("zone_name","var.dns_zone_name"),("resource_group_name",RG),("target","\"afd-${local.name_prefix}.example.invalid\"")],("stg","prod")),
 ("cost_budget","cost_budget",[("name","\"budget-${local.name_prefix}-rg\""),("resource_group_id","azurerm_resource_group.main.id"),("amount","var.monthly_budget"),("action_group_id","module.action_group_critical.id")],ALL),
 ("cost_management_budget","cost_management_budget",[("name","\"budget-${local.name_prefix}-subscription\""),("subscription_id","var.subscription_id"),("amount","var.subscription_budget"),("action_group_id","module.action_group_critical.id")],("prod",)),
 ("cost_anomaly_alert","cost_anomaly_alert",[("name","\"anomaly-${local.name_prefix}\""),("display_name","\"Cost anomaly ${local.name_prefix}\""),("email_subject","\"Cost anomaly\""),("email_addresses","var.cost_contacts")],("stg","prod")),
 ("policy_assignment","policy_assignment",[("name","\"allowed-locations\""),("resource_group_id","azurerm_resource_group.main.id"),("policy_definition_id","var.allowed_locations_policy_id")],ALL),
]

def block(head, attrs):
    w = max([len(a) for a,_ in attrs] or [0])
    return head + " {\n" + "".join("  %-*s = %s\n" % (w, a, v) for a, v in attrs) + "}\n\n"

def write(path, text):
    full = os.path.join(out, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    open(full, "w").write(text)

# What a module of a real project writes into every resource besides what it is: tags, and
# what Terraform is told to leave alone. It makes a declaration as long as a real one.
def tail(module, kind, name):
    return (
        "\n  tags = merge(var.tags, {\n"
        "    component   = \"%s\"\n"
        "    resource    = \"%s.%s\"\n"
        "    managed_by  = \"terraform\"\n"
        "    cost_center = var.cost_center\n"
        "    owner       = var.owner\n"
        "    data_class  = var.data_class\n"
        "  })\n\n"
        "  lifecycle {\n"
        "    # Set by the platform team's policy after creation.\n"
        "    ignore_changes = [\n"
        "      tags[\"created_at\"],\n"
        "      tags[\"created_by\"],\n"
        "      tags[\"updated_at\"],\n"
        "    ]\n"
        "  }\n"
    ) % (module, kind, name)

def resource(module, kind, name, attrs):
    return block('resource "%s" "%s"' % (kind, name), attrs)[:-3] + tail(module, kind, name) + "}\n\n"

for name, (resources, variables, outputs) in M.items():
    d = "infra/modules/%s/" % name
    write(d + "main.tf", BANNER + "".join(resource(name, t, n, a) for t, n, a in resources))
    write(d + "variables.tf", BANNER + "".join('variable "%s" {}\n\n' % v for v in variables + ["tags", "cost_center", "owner", "data_class"]))
    if outputs:
        write(d + "outputs.tf", BANNER + "".join(block('output "%s"' % o, [("value", e)]) for o, e in outputs.items()))

ENV_VARS = ["location","address_space","log_retention_days","short_prefix","storage_replication","tenant_id","purge_protection","connection_reference","api_key_reference","admin_group_object_id","db_sku","redis_capacity","portal_sku","servicebus_sku","dns_zone_name","monthly_budget","subscription_id","subscription_budget","cost_contacts","allowed_locations_policy_id"]
for env in ALL:
    d = "infra/env/%s/" % env
    text = BANNER + block('resource "azurerm_resource_group" "main"', [("name", '"rg-${local.name_prefix}"'), ("location", LOC)])
    text += block("locals", [("name_prefix", '"tsuru-%s"' % env)])
    for call, module, inputs, envs in CALLS:
        if env in envs:
            text += block('module "%s"' % call, [("source", '"../../modules/%s"' % module)] + inputs)
    write(d + "main.tf", text)
    write(d + "variables.tf", BANNER + "".join('variable "%s" {}\n\n' % v for v in ENV_VARS))
print(len(M), "modules", sum(len([c for c in CALLS if e in c[3]]) for e in ALL), "calls")
