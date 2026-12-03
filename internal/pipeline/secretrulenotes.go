package pipeline

// SecretRuleNote says what a rule of the scan looks for, in English and in Japanese, with an
// invented example cut short with "…" (ADR 0099, decision 9): what doctor says of each rule it looked
// with. An example is never of the form itself, so that what repeats it (doctor.json) is not taken
// for a secret.
type SecretRuleNote struct {
	Description, DescriptionJa, Example string
}

// SecretRuleNotes are the notes of every rule SecretRuleNames names.
var SecretRuleNotes = map[string]SecretRuleNote{
	"private-key-block": {"A block of PEM that holds a key.", "PEM 形式の鍵のブロック。", "-----BEGIN … KEY----- から -----END … KEY----- まで"},
	"aws-access-key-id": {"An access key ID of AWS.", "AWS のアクセスキー ID。", "AKIA… (AKIA と英大文字・数字 16 文字以上)"},
	"github-token":      {"A token of GitHub.", "GitHub のトークン。", "ghp_… (16 文字以上)"},
	"slack-token":       {"A token of Slack.", "Slack のトークン。", "xoxb-… (10 文字以上)"},
	"stripe-key":        {"A secret key of Stripe.", "Stripe の秘密鍵。", "sk_live_… (16 文字以上)"},
	"google-api-key":    {"An API key of Google.", "Google の API キー。", "AIza… (39 文字)"},
	"jwt":               {"A JSON Web Token.", "JSON Web Token。", "eyJ… . eyJ… . …"},
	"url-credentials":   {"A password in a URL.", "URL の中のパスワード。", "https://svc:…@db.example.test"},
	"azure-account-key": {"The key of a connection string of Azure Storage or Service Bus.", "Azure Storage や Service Bus の接続文字列のキー。", "AccountKey=…"},
	"azure-sas":         {"A shared access signature of Azure.", "Azure の共有アクセス署名（SAS）。", "…&sig=…"},
	"auth-header":       {"What an Authorization header carries, and a credential of Basic or Bearer.", "Authorization ヘッダーの値と、Basic や Bearer の資格情報。", "Authorization: Bearer …"},
	"login-pair":        {"A login and a password written together after login.", "login のあとに書いたユーザーとパスワードの組。", "login admin/… (数字か記号を含む)"},
	"user-pass-at":      {"A user and a password before a host.", "ホストの前に書いたユーザーとパスワード。", "svc:…@db.example.test"},
	"high-entropy":      {"A random-looking string of 24 characters or more.", "24 文字以上のランダムに見える文字列。", "大文字・小文字・数字が 2 つ以上ずつ混ざった 24 文字以上の列"},
	"worded-value":      {"A value within two words after a word of a login (password, login, user, key).", "ログインの語（password・login・user・key など）の 2 語以内にある値。", "login: svc / … 、ユーザー svc、パスワード …"},
	"value-before-word": {"A value said to be the password.", "パスワードだと書かれた、その前の値。", "… is the root passphrase"},
	"ssh-with":          {"What an ssh command is given with.", "ssh コマンドに添えて書いた値。", "ssh svc@bastion with …"},
	"colon-pair":        {"A user and a password joined by a colon, standing alone.", "コロンでつないだユーザーとパスワード（単独で書いたもの）。", "svc:… (大文字・小文字・数字が混ざる)"},
	"base64-40":         {"About 40 characters of base64 with / or +, as a secret access key of AWS.", "/ か + を含む 40 文字前後の base64（AWS のシークレットアクセスキーの形）。", "40 文字前後の base64 の列"},
	"named-secret-pair": {"A name that suggests a secret and its value, given as a pair.", "秘密らしい名前と値の組（環境変数の一覧など）。", "name: DB_PASSWORD, value: \"…\""},
	"env-secret":        {"NAME=value of an environment, the name suggesting a secret.", "秘密らしい名前の環境変数の NAME=value。", "DB_PASSWORD=…"},
	"assigned-secret":   {"A value in quotes given to a name that suggests a secret.", "秘密らしい名前に引用符で与えた値。", "api_key = \"…\""},
	secretLikeRule:      {"A word such as password or token and a value after it.", "password や token などの語と、そのあとの値。", "the password is …"},
}
