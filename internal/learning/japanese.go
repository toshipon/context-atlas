package learning

// Japanese holds the fixed sentences of a question in Japanese, keyed by the English sentence
// this package writes: what a question asks, what it asks a learner to be able to do and why that
// matters, why its answer is the answer, and the names of what it gives. The
// command line says a question in Japanese with it (ADR 0019); the explorer has the same
// sentences in `packages/explorer/src/i18n/sentences.ts`, and
// `tests/integration/japanese-sentences.test.ts` holds the two to each other. What comes from a
// source (a name, a description, a statement) is never in it, and never looked up in it.
var Japanese = map[string]string{
	// The map of the project (ADR 0090).
	"Say what a command or a feature of the project does.":                                      "プロジェクトのコマンドや機能が何をするかを言える。",
	"Knowing what each one does, you know which to use, and where a question about it belongs.": "それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。",
	"What does this do, as the documents of the project say?":                                   "これは何をしますか？プロジェクトの文書が書いているものを選んでください。",
	"A document of the project says this of it, as a confirmed record. The other options are what it says of other commands and features. The record and its evidence are listed below.": "プロジェクトの文書がこれについてこう書いており、確定したレコードとして記録されています。ほかの選択肢は、別のコマンドや機能について書かれていることです。レコードと根拠を下に示します。",
	"Feature":                                "機能",
	"Say what a part of the project is for.": "プロジェクトの部品が何のためにあるかを言える。",
	"Knowing what each part is for, you know where a change or a question belongs.":                                                                                              "部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。",
	"What is this part of the project for, as its README or its package comment says?":                                                                                           "この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。",
	"Its README or its package comment says this, as a confirmed record. The other options are what other parts say they are for. The record and its evidence are listed below.": "README かパッケージのコメントがこう書いており、確定したレコードとして記録されています。ほかの選択肢は、別の部品が書いている自分の役割です。レコードと根拠を下に示します。",
	"Say which part of the project does a job.":                                                                                                                                  "ある仕事をプロジェクトのどの部品が担うかを言える。",
	"When you have to change how the project does something, you know where to start.":                                                                                           "プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。",
	"Which part of the project does this, as its README or its package comment says?":                                                                                            "これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。",
	"Its README or its package comment says this, as a confirmed record. The other options say they do other things. The record and its evidence are listed below.":              "README かパッケージのコメントがこう書いており、確定したレコードとして記録されています。ほかの選択肢は、別のことをすると書いている部品です。レコードと根拠を下に示します。",
	"What it does": "担うこと",
	"Follow a process of the service step by step, as its documents list it.":                                                                                            "サービスの処理の流れを、文書が並べている手順どおりにたどれる。",
	"Knowing the order, you can tell where a request or a job is when something goes wrong.":                                                                             "順番が分かれば、何かがおかしいときに、依頼や処理がどこまで進んでいるかが分かる。",
	"In this flow, which step comes right after this one?":                                                                                                               "この流れで、この手順のすぐ次に来るのはどれですか？",
	"The document lists the steps of this flow in this order, as confirmed records. The other options are other steps. The records and their evidence are listed below.": "文書はこの流れの手順をこの順に並べており、確定したレコードとして記録されています。ほかの選択肢は別の手順です。レコードと根拠を下に示します。",
	"Flow": "流れ",
	"Step": "手順",
	"Say what a word of the service means, as its list of terms defines it.":                                                                      "サービスの言葉が何を意味するかを、用語の一覧の定義どおりに言える。",
	"With the words of the service, you read its documents and talk to its people without guessing.":                                              "サービスの言葉が分かれば、文書を読むときも、関わる人と話すときも推測に頼らずに済む。",
	"What does this word mean in this project?":                                                                                                   "このプロジェクトで、この言葉は何を意味しますか？",
	"The list of terms defines it so, as a confirmed record. The other options define other words. The record and its evidence are listed below.": "用語の一覧がこう定義しており、確定したレコードとして記録されています。ほかの選択肢は別の言葉の定義です。レコードと根拠を下に示します。",
	"Term": "用語",
	// What a change reaches.
	"Say what else a change to this part reaches, before you make it.":                                                                                                                   "この部品を変える前に、その変更がほかのどこに及ぶかを言える。",
	"Before changing it, you know what else to check, and whom to tell.":                                                                                                                 "変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。",
	"Which of these would a change to this entity reach? A change reaches what has a chain of recorded relationships leading to the entity, directly or through others.":                 "このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。",
	"A chain of confirmed relationships leads from the answer to the entity; no record of any standing leads there from the other options. The chain and its evidence are listed below.": "答えからこのエンティティへ、確定した関係をたどってつながります。ほかの選択肢からは、どの確度のレコードでもつながりません。たどった関係と根拠を下に示します。",
	"Entity that changes": "変更するエンティティ",
	"In":                  "場所",
	// How the parts connect.
	"Trace how a part of the system connects to the others.":                                                                                                         "システムの部品が、ほかの部品とどうつながっているかをたどれる。",
	"When this part fails or has to change, you know which other part to look at next.":                                                                              "この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。",
	"Which of these is this part connected to by this relationship?":                                                                                                 "この部品は、この関係でどれとつながっていますか？",
	"This relationship is recorded as a confirmed record; none of this type leads from the part to the other options. The record and its evidence are listed below.": "この関係は確定したレコードとして記録されています。この部品からほかの選択肢へは、この種類の関係は記録されていません。レコードと根拠を下に示します。",
	"Part":              "部品",
	"Relationship type": "関係の種類",
	// Why a decision was made.
	"Explain why a decision of the project was made, as its record gives the reason.":                                                                                                                  "プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。",
	"Knowing why it was decided, you can tell whether a change still fits the decision or calls for a new one.":                                                                                        "なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。",
	"Why was this decided? Which is the reason its record gives?":                                                                                                                                      "なぜこう決まったのですか？その記録が書いている理由はどれですか？",
	"The record of the decision states this as its context, as a confirmed record. The other options are reasons the project gives for other things. The records and their evidence are listed below.": "決定の記録は、これを背景（Context）として書いており、確定したレコードとして記録されています。ほかの選択肢は、このプロジェクトが別の事柄について挙げている理由です。レコードと根拠を下に示します。",
	"Decision record": "決定の記録",
	"Decision":        "決定",
	"About":           "対象",
	// Why something is as it is, as a decision says.
	"Explain why something of the project is as it is, as the decision about it says.":                                                                         "プロジェクトのあるものがなぜそうなっているかを、それについての決定が書いている理由で説明できる。",
	"Why is this as it is? Which is the reason the decision gives?":                                                                                            "これはなぜこうなっているのですか？決定が書いている理由はどれですか？",
	"A confirmed decision about it says this. The other options are reasons the project gives for other things. The record and its evidence are listed below.": "これについての確定した決定がこう書いています。ほかの選択肢は、このプロジェクトが別の事柄について挙げている理由です。レコードと根拠を下に示します。",
	// Why something is as it is, as a comment says.
	"Explain why something is set as it is, as the people who wrote it say in a comment next to it.":          "あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。",
	"A reason kept only in a comment is easy to undo by mistake; knowing it keeps you from changing it back.": "コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。",
	"Why is this as it is? A comment next to it in the source gives the reason: which?":                       "これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？",
	"The source holds this comment next to it, where the evidence below points. A comment is what someone wrote: the index records it as an inference, not as a confirmed fact, and it may be out of date. The other options are reasons comments give next to other things.": "ソースには、下の根拠が指す場所に、これの隣にこのコメントがあります。コメントは誰かが書いたもので、インデックスは確定した事実ではなく推測として記録しており、古くなっていることもあります。ほかの選択肢は、別のものの隣のコメントが挙げている理由です。",
	"Next to": "コメントが付いているもの",
	// A proposal, with its standing.
	"Say what a proposal would change if it were accepted as it asks, and that it is not decided.":                                                                                                "提案が求めるとおりに通ったら何が変わるかと、それがまだ決まっていないことを言える。",
	"Someone new hears of a proposal as if it were decided; knowing what it would change, and that it is still open, you neither build on it nor miss it.":                                        "新しく来た人は、提案を決まったことのように聞いてしまいがちだ。何が変わるのかと、まだ決まっていないことを知っていれば、それを前提に作り込むことも、見落とすこともない。",
	"This is still a proposal: it is not decided. If it were accepted as it asks, which of these would change?":                                                                                   "これはまだ提案中で、決まっていません。求めるとおりに通ったら、どれが変わりますか？",
	"The proposal asks to change this. The index records it as a proposal, not as a decision: it may never be accepted. The records are listed below with their status, and the lines they cite.": "提案はこれを変えるよう求めています。インデックスはこれを決定ではなく提案として記録しており、通らないこともあります。レコードを確度とともに、引用している行とあわせて下に示します。",
	"Proposal":               "提案",
	"Recorded as a proposal": "提案として記録されていること",
	// A disagreement, with its standing.
	"Say what two sources disagree about. Neither is said to be right.":                                                                "2 つのソースが何について食い違っているかを言える。どちらが正しいとも言いません。",
	"Where the sources disagree, the one you read first may be the wrong one; knowing where, you check both before you act.":           "ソースが食い違っているところでは、最初に読んだほうが間違っているかもしれない。どこが食い違っているかを知っていれば、動く前に両方を確かめられる。",
	"The records say that this source and another disagree. What do they disagree about?":                                              "レコードによると、このソースと別のソースが食い違っています。何について食い違っていますか？",
	"The records say that these disagree. Neither side is called right: read the lines of both below, with the status of each record.": "レコードは、これらが食い違っていると記録しています。どちらが正しいとも言いません。両方の行を、各レコードの確度とともに下で読んでください。",
	"Source":                     "ソース",
	"Recorded as a disagreement": "矛盾として記録されていること",
	// Why a proposed record proposes what it proposes (ADR 0097).
	"Explain why a record of the project proposes what it proposes, as it gives the reason, and that it is not decided.":                                                                                                                                                        "プロジェクトの記録がなぜそれを提案しているかを、記録が書いている理由で説明でき、まだ決まっていないことを言える。",
	"Knowing why it is proposed, you can tell whether a change answers the same need, and you do not take the proposal for a decision.":                                                                                                                                         "なぜ提案されたかが分かれば、ある変更が同じ必要に応えるものかを判断でき、提案を決定と取り違えずに済む。",
	"This record is still a proposal: it is not decided. Why does it propose this? Which is the reason it gives?":                                                                                                                                                               "この記録はまだ提案中で、決まっていません。なぜこれを提案しているのですか？記録が書いている理由はどれですか？",
	"The record states this as its context, as a confirmed record. What it proposes is recorded as a proposal, not as a decision: it may never be accepted. The other options are reasons the project gives for other things. The records and their evidence are listed below.": "記録は、これを背景（Context）として書いており、確定したレコードとして記録されています。提案している内容は決定ではなく提案として記録されており、通らないこともあります。ほかの選択肢は、このプロジェクトが別の事柄について挙げている理由です。レコードと根拠を下に示します。",
	"Proposed record": "提案中の記録",
	"Proposed":        "提案していること",
	// Which of the values records name a setting is set to (ADR 0097).
	"Say which of the values the records name for a setting it is set to now, and what the others are.":                                                                 "設定について記録が挙げている値のうち、今どれに設定されているかと、ほかの値が何なのかを言える。",
	"Someone new who reads an open issue or an old document first takes its value for the setting; knowing which one is set, and why, you check before you rely on it.": "新しく来た人は、先に読んだ未完了の課題や古い文書の値を設定の値だと思いがちだ。どれが設定されていて、なぜなのかを知っていれば、頼る前に確かめられる。",
	"Records of the project name different values for this setting. Which one is it set to now?":                                                                        "この設定について、プロジェクトの記録が別々の値を挙げています。今はどれに設定されていますか？",
	"The configuration sets the value a confirmed decision decided. A proposal that asks for another is not decided: it may never be accepted. Where a document says another, the records say they disagree. Neither side is called right; what is asked is only what is set now. The records are listed below with their status, and the lines they cite.": "設定は、確定した決定が決めた値になっています。別の値を求める提案は決まっておらず、通らないこともあります。文書が別の値を書いているところは、レコードが食い違いとして記録しています。どちらが正しいとも言いません。問うているのは、今の設定だけです。レコードを確度とともに、引用している行とあわせて下に示します。",
	"Setting": "設定",
}

// InJapanese is the Japanese of a sentence this package wrote, or the sentence as it came.
func InJapanese(sentence string) string {
	if said, ok := Japanese[sentence]; ok {
		return said
	}
	return sentence
}
