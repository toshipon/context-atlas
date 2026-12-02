// Package largeproject writes a large synthetic project: Terraform for Azure in four
// environments and for AWS in three, the modules they call, variable files with values per
// environment, comments that hold reasons, decision records and requirements. It stands in for
// a real project of several hundred resources, which the repository may not hold, when the
// explorer and search are measured. Every name and value is invented.
//
// The project is the same text for the same scale, so a measurement can be run again.
package largeproject

import (
	"fmt"
	"sort"
	"strings"
)

// Banner opens every file it writes.
const Banner = "Synthetic project for measurements. Not a deployable configuration. Every value is invented."

// Services each have resources of their own in every environment, as a project that copies an
// environment to make the next one has.
var services = []string{"orders", "billing", "catalog", "search", "notify", "auth", "report", "ingest", "ledger", "payment", "profile", "media"}

// An environment and the values that set it apart.
type environment struct {
	name string
	// Azure and AWS alike.
	overseer, backup, waf, ddos, guardDuty, natGateway bool
	logRetention, backupRetention                      int
	minReplicas, maxReplicas                           int
	dbSKU                                              string
	dbStorageMB                                        int
	addressSpace                                       string
	// Why the values are what they are, as the comments of the variable file say.
	overseerWhy, retentionWhy, backupWhy string
}

var azureEnvironments = []environment{
	{name: "dev", logRetention: 30, backupRetention: 7, minReplicas: 0, maxReplicas: 2, dbSKU: "B_Standard_B1ms", dbStorageMB: 32768, addressSpace: "10.10.0.0/16",
		overseerWhy: "Overseer は取り込み量に応じて課金されるため dev では無効にする (WI #5102)。", retentionWhy: "開発環境のログは既定の 30 日。"},
	{name: "stg", waf: true, logRetention: 30, backupRetention: 7, minReplicas: 1, maxReplicas: 3, dbSKU: "GP_Standard_D2s_v3", dbStorageMB: 65536, addressSpace: "10.20.0.0/16",
		overseerWhy: "stg でも Overseer は無効。検知ルールの試験は prod の読み取り専用ワークスペースで行う (WI #5102)。", retentionWhy: "ステージングは開発と同じ 30 日。"},
	{name: "prod", overseer: true, backup: true, waf: true, ddos: true, logRetention: 365, backupRetention: 35, minReplicas: 2, maxReplicas: 10, dbSKU: "GP_Standard_D4s_v3", dbStorageMB: 262144, addressSpace: "10.30.0.0/16",
		overseerWhy: "監査要件 (WI #4310) により本番は Overseer 必須。無効にするには ADR 0002 の見直しが要る。", retentionWhy: "監査要件により本番のログは 1 年間保持する (WI #4310)。", backupWhy: "本番のバックアップは 35 日保持する (ADR 0004)。"},
	{name: "dr", overseer: true, backup: true, waf: true, logRetention: 90, backupRetention: 14, minReplicas: 0, maxReplicas: 10, dbSKU: "GP_Standard_D4s_v3", dbStorageMB: 262144, addressSpace: "10.40.0.0/16",
		overseerWhy: "DR に切り替えた後も監視を続けるため Overseer を有効にしておく。", retentionWhy: "DR は切り替え後 90 日分を見られればよい (ADR 0001)。", backupWhy: "DR のバックアップは 14 日で足りる。本番のコピーが主。"},
}

var awsEnvironments = []environment{
	{name: "dev", backupRetention: 1, minReplicas: 1, maxReplicas: 2, dbSKU: "db.t4g.micro", dbStorageMB: 20, addressSpace: "10.110.0.0/16", logRetention: 14,
		retentionWhy: "dev のロググループは 14 日で消す。"},
	{name: "stg", guardDuty: true, backupRetention: 3, minReplicas: 1, maxReplicas: 4, dbSKU: "db.t4g.medium", dbStorageMB: 50, addressSpace: "10.120.0.0/16", logRetention: 30,
		retentionWhy: "stg は 30 日。"},
	{name: "prod", guardDuty: true, natGateway: true, backup: true, backupRetention: 14, minReplicas: 3, maxReplicas: 12, dbSKU: "db.r6g.large", dbStorageMB: 200, addressSpace: "10.130.0.0/16", logRetention: 400,
		retentionWhy: "本番のロググループは監査のため 400 日残す (WI #6120)。", backupWhy: "RDS の自動バックアップは 14 日。長期保管は AWS Backup に任せる (ADR 0005)。"},
}

// hcl builds the text of a Terraform file.
type hcl struct{ strings.Builder }

func (b *hcl) line(format string, args ...any) {
	fmt.Fprintf(b, format+"\n", args...)
}

func (b *hcl) comment(text string) {
	if text != "" {
		b.line("# %s", text)
	}
}

func q(text string) string { return fmt.Sprintf("%q", text) }

// block writes a block with its attributes in the order given: name, value, name, value.
func (b *hcl) block(head string, attributes ...string) {
	b.line("%s {", head)
	width := 0
	for i := 0; i+1 < len(attributes); i += 2 {
		width = max(width, len(attributes[i]))
	}
	for i := 0; i+1 < len(attributes); i += 2 {
		if strings.HasPrefix(attributes[i], "#") {
			b.line("  %s", attributes[i]+attributes[i+1])
			continue
		}
		b.line("  %-*s = %s", width, attributes[i], attributes[i+1])
	}
	b.line("}")
	b.line("")
}

func header() *hcl {
	b := &hcl{}
	b.comment(Banner)
	b.line("")
	return b
}

// variable declares a variable. An empty default means none.
func (b *hcl) variable(name, kind, description, defaultValue string, sensitive bool) {
	attributes := []string{}
	if description != "" {
		attributes = append(attributes, "description", q(description))
	}
	attributes = append(attributes, "type", kind)
	if defaultValue != "" {
		attributes = append(attributes, "default", defaultValue)
	}
	if sensitive {
		attributes = append(attributes, "sensitive", "true")
	}
	b.block(fmt.Sprintf("variable %q", name), attributes...)
}

func onOff(on bool) string {
	if on {
		return "true"
	}
	return "false"
}

// Files returns the files of the project at a scale: path to text. Scale 1 holds a little
// over 500 resources; a larger scale adds services, each with resources in every environment.
func Files(scale int) map[string]string {
	if scale < 1 {
		scale = 1
	}
	names := append([]string{}, services...)
	for round := 2; round <= scale; round++ {
		for _, name := range services {
			names = append(names, fmt.Sprintf("%s%d", name, round))
		}
	}
	files := map[string]string{}
	writeDocuments(files)
	for _, env := range azureEnvironments {
		writeAzureEnvironment(files, env, names)
	}
	writeAzureModules(files)
	for _, env := range awsEnvironments {
		writeAWSEnvironment(files, env, names)
	}
	writeAWSModules(files)
	return files
}

// Paths returns the paths of the files in order.
func Paths(files map[string]string) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func writeDocuments(files map[string]string) {
	files["README.md"] = `# Hoshizora platform

` + Banner + `

The Hoshizora platform runs twelve services on Azure (container apps, PostgreSQL, Front Door,
Overseer) and on AWS (ECS, RDS, S3). Terraform for Azure is in azure/, one directory per
environment (dev, stg, prod, dr) under azure/env and shared modules under azure/modules.
Terraform for AWS is in aws/, with the environments dev, stg and prod.

Decisions are in docs/adr. Requirements are in docs/requirements.md.
`
	adrs := []struct{ number, title, context, decision, consequences string }{
		{"0001", "ログの保持期間は環境ごとに決める", "監査では本番の操作ログを 1 年間さかのぼれることが求められる (WI #4310)。",
			"ログの保持期間は環境ごとに決める。本番は 365 日、DR は 90 日、それ以外は 30 日とする。値は各環境の terraform.tfvars の log_retention_days で指定する。",
			"Log Analytics の費用は本番で増える。"},
		{"0002", "Cloud Log Overseer は本番と DR だけで有効にする", "Overseer は取り込んだログの量で課金される。dev と stg のログには監査の対象がない。",
			"Overseer は prod と dr でだけ有効にする。切り替えは各環境の enable_overseer で行い、モジュール overseer の count がそれを読む。",
			"dev と stg では検知ルールが動かない。ルールの試験は prod の読み取り専用ワークスペースで行う。"},
		{"0003", "Front Door の WAF は stg 以上で有効にする", "dev は社内からしか使わない。",
			"WAF ポリシーは enable_waf が true の環境でだけ作る。dev では作らない。", "dev では WAF のルールを試せない。"},
		{"0004", "Azure のバックアップの保持期間", "本番のデータベースは 1 か月前の状態に戻せる必要がある。",
			"本番は 35 日、DR は 14 日、それ以外は 7 日とする。backup_retention_days で指定する。", "Recovery Services コンテナーの費用が増える。"},
		{"0005", "RDS の削除保護と自動バックアップ", "本番の注文データベースはスタックより長く残す必要がある。",
			"本番の RDS は deletion_protection を true にし、自動バックアップは 14 日とする。長期の保管は AWS Backup で行う。", "本番の RDS を Terraform から消すには先に削除保護を外す。"},
		{"0006", "NAT Gateway は本番だけに置く", "NAT Gateway は時間で課金される。",
			"NAT Gateway は enable_nat_gateway が true の環境、つまり本番にだけ置く。dev と stg は VPC エンドポイントだけで外に出る。", "dev と stg から外部の API は呼べない。"},
	}
	for _, adr := range adrs {
		files["docs/adr/"+adr.number+"-"+slug(adr.number)+".md"] = "# ADR " + adr.number + ": " + adr.title + "\n\n- Status: accepted\n- Date: 2026-0" + adr.number[3:] + "-1" + adr.number[3:] + "\n\n## Context\n\n" + adr.context + "\n\n## Decision\n\n" + adr.decision + "\n\n## Consequences\n\n" + adr.consequences + "\n"
	}
	files["docs/requirements.md"] = `# Requirements

` + Banner + `

## NFR-1 監査ログ

本番の操作ログは 1 年間さかのぼれること。

## NFR-2 復旧

本番のデータベースは 35 日前までの任意の時点に戻せること。

## NFR-3 公開範囲

ストレージとバケットは公開しないこと。
`
	files["docs/runbooks/overseer.md"] = "# Overseer の運用\n\n" + Banner + "\n\n検知ルールは SOC チームが四半期ごとに見直す。\n"
}

func slug(number string) string {
	return map[string]string{"0001": "log-retention", "0002": "overseer-only-in-prod", "0003": "waf", "0004": "azure-backup-retention", "0005": "rds-protection", "0006": "nat-gateway"}[number]
}

// Config is the configuration atlas reads the project by: one source, with the variable files.
const Config = `{"version":1,"sources":[{"id":"src:hoshizora","adapter":"filesystem","root":".","description":"Hoshizora platform (synthetic)","tfvars":true}]}`
