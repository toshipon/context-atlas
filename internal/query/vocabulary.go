package query

import (
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// VocabularyGroups are words of the field that answer each other across the two languages of a
// project and across the names a service goes by (ADR 0074): a reader asks for バックアップ where
// the index says backup, and for RDS where it says aws_db_instance. Every word of a group answers
// every other, as in relatedGroups. A word written with a space, or a word of a script written
// without spaces that is longer than two characters, is a phrase: one concept, found whole
// (phrases). A word with a colon or an underscore is the type of a resource, which only the
// index holds (typeWords). The explorer reads the same groups from its data document
// (`searchVocabulary`), as it knows no word of a domain itself (ADR 0006).
var VocabularyGroups = [][]string{
	{"バックアップ", "backup", "backups"},
	{"データベース", "database", "databases", "aws:db_instance", "aws_db_instance", "aws:rds_cluster", "aws_rds_cluster", "aws:dynamodb_table", "aws_dynamodb_table", "azure:mssql_database", "azurerm_mssql_database", "azure:postgresql_flexible_server", "azurerm_postgresql_flexible_server", "azure:cosmosdb_account", "azurerm_cosmosdb_account", "google_sql_database_instance"},
	{"rds", "aws:db_instance", "aws_db_instance", "aws:rds_cluster", "aws_rds_cluster"},
	{"暗号化", "暗号", "encryption", "encrypted"},
	{"ログ", "log", "logs", "logging"},
	{"監視", "monitoring", "monitor"},
	{"アラート", "アラーム", "alert", "alerts", "alarm", "alarms"},
	{"通知", "notification", "notifications"},
	{"ネットワーク", "network", "networks"},
	{"サブネット", "subnet", "subnets"},
	{"仮想ネットワーク", "virtual network", "vpc", "vnet", "aws:vpc", "aws_vpc", "azure:virtual_network", "azurerm_virtual_network", "google_compute_network"},
	{"セキュリティグループ", "security group", "aws:security_group", "aws_security_group", "azure:network_security_group", "azurerm_network_security_group"},
	{"ロードバランサー", "ロードバランサ", "load balancer", "alb", "elb", "aws:lb", "aws_lb", "aws_alb", "azure:lb", "azurerm_lb", "azurerm_application_gateway", "google_compute_forwarding_rule"},
	{"キャッシュ", "cache", "redis", "aws_elasticache_cluster", "aws_elasticache_replication_group", "azurerm_redis_cache"},
	{"キュー", "queue", "queues", "aws:sqs_queue", "aws_sqs_queue", "azurerm_servicebus_queue", "azurerm_storage_queue"},
	{"service bus", "サービスバス", "azure:servicebus_namespace", "azurerm_servicebus_namespace", "azurerm_servicebus_queue", "azurerm_servicebus_topic"},
	{"key vault", "キーコンテナー", "azure:key_vault", "azurerm_key_vault"},
	{"cosmos db", "azure:cosmosdb_account", "azurerm_cosmosdb_account"},
	{"event hubs", "event hub", "azurerm_eventhub_namespace", "azurerm_eventhub"},
	{"app service", "azurerm_linux_web_app", "azurerm_windows_web_app", "azurerm_app_service", "azurerm_service_plan"},
	{"cloud run", "google_cloud_run_service", "google_cloud_run_v2_service"},
	{"cloud sql", "google_sql_database_instance"},
	{"ec2", "仮想マシン", "virtual machine", "vm", "aws:instance", "aws_instance", "azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine", "google_compute_instance"},
	{"kubernetes", "k8s", "eks", "aks", "gke", "aws_eks_cluster", "azurerm_kubernetes_cluster", "google_container_cluster"},
	{"cdn", "cloudfront", "aws_cloudfront_distribution", "azurerm_cdn_profile", "azurerm_cdn_frontdoor_profile"},
	{"権限", "permission", "permissions"},
	{"ロール", "role", "roles"},
	{"認証", "authentication"},
	{"証明書", "certificate", "certificates"},
	{"シークレット", "secret", "secrets"},
	{"コンテナ", "コンテナー", "container", "containers"},
	{"関数", "function", "functions"},
	{"ストレージ", "storage"},
	{"バケット", "bucket", "buckets", "aws:s3_bucket", "aws_s3_bucket", "google_storage_bucket"},
	{"復旧", "リストア", "recovery", "restore"},
	{"可用性", "availability"},
	{"コスト", "料金", "cost", "costs"},
	{"環境", "environment", "environments"},
	{"設定", "configuration", "settings"},
	{"変数", "variable", "variables"},
	{"要件", "requirement", "requirements"},
	{"決定", "decision", "decisions"},
	// The words of failures and of redundancy (ADR 0098).
	{"障害", "incident", "incidents", "outage", "outages", "failure", "failures", "failover", "fault", "faults"},
	{"フェイルオーバー", "failover"},
	{"災害", "disaster", "disasters"},
	{"障害復旧", "災害復旧", "disaster recovery"},
	{"冗長", "冗長化", "冗長性", "redundancy", "redundant", "multi-az", "multi az"},
	// The words of a question about a name and what it may hold (ADR 0098).
	{"名前", "name", "names"},
	{"文字", "character", "characters", "letter", "letters"},
	// The words of operations (ADR 0085).
	{"リリース", "release", "releases", "deploy", "deployment"},
	{"デプロイ", "deploy", "deploys", "deployment", "deployments"},
	{"切り戻し", "切戻し", "ロールバック", "rollback", "rollbacks", "roll back"},
	{"検証環境", "ステージング", "staging", "stg"},
	{"本番環境", "本番", "production", "prod"},
	{"開発環境", "development", "dev"},
	{"運用", "operations", "operation", "ops"},
	{"手順", "手順書", "procedure", "procedures", "runbook", "runbooks"},
	{"検索", "search", "searches"},
	{"日本語", "japanese"},
	{"英語", "english"},
	{"質問", "question", "questions"},
	{"回答", "答え", "answer", "answers"},
	{"監査", "audit", "auditing"},
	{"スケール", "スケーリング", "scale", "scaling", "autoscaling"},
	{"ポート", "port", "ports"},
	{"サービス", "service", "services"},
	{"保持", "保持期間", "保存期間", "retention"},
	{"削除", "deletion", "delete"},
	{"削除保護", "deletion protection"},
	{"エンドポイント", "endpoint", "endpoints"},
	// The words of text and of waiting (ADR 0152).
	{"文字列", "string", "strings"},
	{"全角", "full-width", "fullwidth"},
	{"半角", "half-width", "halfwidth"},
	{"タイムアウト", "timeout", "timeouts"},
	// The words of an index that is updated by what changed (ADR 0161).
	{"差分", "incremental", "diff"},
	{"インデックス", "index", "indexes"},
	{"ドメイン", "domain", "domains"},
}

// vocabularyJSON is the vocabulary as the explorer reads it from its data document: the explorer
// knows no word of a domain itself (ADR 0006).
func vocabularyJSON() []any {
	out := make([]any, len(VocabularyGroups))
	for i, group := range VocabularyGroups {
		words := make([]any, len(group))
		for j, word := range group {
			words[j] = word
		}
		out[i] = words
	}
	return out
}

// conceptWord is how a word of a group is written as a word of the index: a phrase written with
// spaces is one word without them.
func conceptWord(word string) string { return strings.ReplaceAll(word, " ", "") }

// VocabularyWord is a word of the index that answered a term through the vocabulary, as the
// table writes it: a phrase found joined (securitygroup) is the phrase (security group).
func VocabularyWord(term, word string) string {
	for _, group := range VocabularyGroups {
		if !slices.Contains(group, term) {
			continue
		}
		for _, entry := range group {
			if entry != word && conceptWord(entry) == word {
				return entry
			}
		}
	}
	return word
}

// A phrase of the vocabulary: the words it is written in (one, for a script without spaces) and
// the word it stands for.
type phrase struct {
	words   []string
	concept string
}

// phrases are the phrases of the vocabulary, longest first, so that サービスバス is found before
// サービス.
var phrases = func() []phrase {
	seen := map[string]bool{}
	var out []phrase
	for _, group := range VocabularyGroups {
		for _, word := range group {
			parts := strings.Fields(word)
			if seen[word] || (len(parts) < 2 && !(unspaced([]rune(word)[0]) && len([]rune(word)) > 2)) {
				continue
			}
			seen[word] = true
			out = append(out, phrase{words: parts, concept: conceptWord(word)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := jstext.Len16(strings.Join(out[i].words, " ")), jstext.Len16(strings.Join(out[j].words, " ")); a != b {
			return a > b
		}
		return jstext.Less(out[i].concept, out[j].concept)
	})
	return out
}()

// isPhrase holds the words the phrases stand for.
var isPhrase = func() map[string]bool {
	out := map[string]bool{}
	for _, p := range phrases {
		out[p.concept] = true
	}
	return out
}()

// piece is a stretch of a run of letters and digits: written with spaces between its words, or
// without.
type piece struct {
	text     string
	unspaced bool
}

// piecesOf splits a lower-cased text into its pieces, in order.
func piecesOf(lower string) []piece {
	var out []piece
	for _, run := range word.FindAllString(lower, -1) {
		characters := []rune(run)
		for start := 0; start < len(characters); {
			end := start + 1
			for end < len(characters) && unspaced(characters[end]) == unspaced(characters[start]) {
				end++
			}
			out = append(out, piece{text: string(characters[start:end]), unspaced: unspaced(characters[start])})
			start = end
		}
	}
	return out
}

// wordsOf returns the words of one piece: itself, or every pair of neighbouring characters.
func wordsOf(p piece) []string {
	characters := []rune(p.text)
	if !p.unspaced || len(characters) == 1 {
		return []string{p.text}
	}
	words := make([]string, 0, len(characters)-1)
	for at := 0; at+1 < len(characters); at++ {
		words = append(words, string(characters[at:at+2]))
	}
	return words
}

// phraseAt returns the phrase written in spaced pieces from position at, if one is.
func phraseAt(pieces []piece, at int) (phrase, bool) {
	for _, candidate := range phrases {
		if len(candidate.words) < 2 || at+len(candidate.words) > len(pieces) {
			continue
		}
		matches := true
		for offset, w := range candidate.words {
			if pieces[at+offset].unspaced || pieces[at+offset].text != w {
				matches = false
				break
			}
		}
		if matches {
			return candidate, true
		}
	}
	return phrase{}, false
}

// concepts returns the words of the phrases a text holds, in the order they are found.
func concepts(pieces []piece) []string {
	var out []string
	for at, p := range pieces {
		if p.unspaced {
			for _, candidate := range phrases {
				if len(candidate.words) == 1 && strings.Contains(p.text, candidate.words[0]) {
					out = append(out, candidate.concept)
				}
			}
		} else if found, ok := phraseAt(pieces, at); ok {
			out = append(out, found.concept)
		}
	}
	return out
}

// queryTerms returns the words of a query as tokenize reads them, and after them the phrases of
// the vocabulary it holds, in the order they are written: in a stretch without spaces, the
// longest that starts first. A word of a phrase belongs to it (owners): it counts for an entity
// only where the phrase does, so that "service" of "Service Bus" finds no service connection
// (ADR 0074). A word that is also written outside a phrase belongs to none.
func queryTerms(text string) ([]string, map[string]string) {
	lower := jstext.ToLower(jstext.FoldWidth(text))
	pieces := piecesOf(lower)
	var words, found []string
	owned := map[string]string{}
	free := map[string]bool{}
	for at := 0; at < len(pieces); {
		p := pieces[at]
		if !p.unspaced {
			if matched, ok := phraseAt(pieces, at); ok {
				found = append(found, matched.concept)
				for _, w := range matched.words {
					words = append(words, w)
					owned[w] = matched.concept
				}
				at += len(matched.words)
				continue
			}
			words = append(words, p.text)
			free[p.text] = true
			at++
			continue
		}
		characters := []rune(p.text)
		// The characters each phrase of this stretch covers: the longest that starts first.
		cover := make([]string, len(characters))
		for i := 0; i < len(characters); {
			matched := false
			for _, candidate := range phrases {
				w := []rune(candidate.words[0])
				if len(candidate.words) == 1 && i+len(w) <= len(characters) && string(characters[i:i+len(w)]) == candidate.words[0] {
					found = append(found, candidate.concept)
					for k := i; k < i+len(w); k++ {
						cover[k] = candidate.concept
					}
					i += len(w)
					matched = true
					break
				}
			}
			if !matched {
				i++
			}
		}
		pieceWords := wordsOf(p)
		for start, w := range pieceWords {
			words = append(words, w)
			// A pair of characters belongs to a phrase when both are of it.
			if len(characters) > 1 && cover[start] != "" && cover[start] == cover[start+1] {
				owned[w] = cover[start]
			} else {
				free[w] = true
			}
		}
		at++
	}
	for _, w := range joined.FindAllString(lower, -1) {
		words = append(words, w)
		free[w] = true
	}
	for w := range free {
		delete(owned, w)
	}
	return append(words, found...), owned
}

// typeWords are the types an entity is of, as the vocabulary names them: its type when a domain
// gave it one (aws:db_instance), and the type its name begins with when it is a resource whose
// type no domain knows (aws_sqs_queue.jobs).
func typeWords(entity *core.Entity) []string {
	var out []string
	if strings.Contains(entity.Type, ":") {
		out = append(out, jstext.ToLower(entity.Type))
	}
	if entity.Type == "resource" {
		name := strings.TrimPrefix(jstext.ToLower(entity.Name), "data.")
		if at := strings.Index(name, "."); at > 0 && strings.Contains(name[:at], "_") {
			out = append(out, name[:at])
		}
	}
	return out
}
