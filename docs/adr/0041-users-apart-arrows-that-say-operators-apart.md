---
id: adr-0041
date: 2026-11-28
---

# ADR 0041: Users apart from systems outside, arrows that say what goes along them, operators apart

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  refines what ADR 0039 and 0040 draw and say on the wiki.
- Date: 2026-11-28
- Builds on: ADR 0040 (what a reader is shown of the wiki), ADR 0039 (the wiki).

## Context

The coordinator rebuilt the owner's wiki after ADR 0040 and passed it: the overview opens with what
the service is, the drawing has about 14 boxes in layers. Five things remained:

1. システムの構成 said the way through in one sentence that held the note under a label as it was
   (Akamai CDN/WAF（・DDoS Protection ・グローバル負荷分散 …）) and an empty アプリ（）.
2. The drawing's Internet（10） held the clients of the users and the systems outside together: the
   document draws them in one group, Internet, which says neither.
3. 4 機能 mixed the features of operators with those of users in the contents.
4. The overview had 主な機能 twice: the list of features and a heading a model wrote.
5. Only the overview was pictured and graded.

As before, the owner's project was not read here. The big-picture fixture draws its users and its
systems outside in one group, Internet; the note under the label of its CDN begins with what it is
and goes on with a list (Front Door ・DDoS 対策 ・グローバル負荷分散); three of its arrows have no
words.

## Decisions

1. **A group that says neither is drawn apart.** A group whose title names no layer is split box by
   box: someone who uses the service (利用者, 投資家, 保護者, 運営者, 管理者, client, browser,
   operator…) is a user, every other box a system outside; a group none of whose boxes is a user stays
   as it is drawn. The words are a list in `internal/wiki/architecture.go`.
2. **Every arrow says what goes along it.** An arrow drawn without words says it by the layers it
   joins: from users to the edge, the gateway or an app, HTTPS; from a system outside to an app, a
   webhook; to or from messaging, messages; to or from data, reads and writes; else requests. It is
   an inference and drawn dashed, as an arrow worked out from the records is. An arrow that stands
   for several keeps two of their words.
3. **A note under a label is said only when its first item is a short name.** In a sentence, a box
   is named with what its note says first when that is a name of 24 characters or fewer (Front Door,
   PostgreSQL); a note that begins as a list says nothing in a sentence. No parentheses are left
   empty. システムの構成 is one sentence of the way through, then each layer in two or three
   sentences (its parts, what comes from where, where it goes).
4. **The features of operators apart.** A page of a feature says who uses it (`audience`); the
   contents put the features of operators under a heading of their own inside 4 機能, so do the page
   of features and the Markdown, and the overview lists the features of users only, under 利用者向け
   の機能の一覧, which no heading a model writes repeats.
5. **The rubric covers the pages of flows and features.** In a browser: every page of a flow has its
   diagram drawn, every step cited and a name that is no file's; every page of a feature opens with
   what its documents file it under, has three paragraphs or more and its entries or documents; the
   way through and each layer are two sentences or more with no empty parentheses and no note that
   begins as a list; users and systems outside are separate boxes and every arrow has words; the
   features of operators come under their heading and not on the overview; no heading of the
   overview twice. Pictures of a flow of steps and of a feature of operators join the others.

## Measured

On the big-picture fixture, summarized with the fake, in a browser:

| Check                                                        | Before                   | This ADR                                                                       |
| ------------------------------------------------------------ | ------------------------ | ------------------------------------------------------------------------------ |
| Users and systems outside drawn in one box                   | 分析基盤…: Internet（8） | users 個人投資家, 運営者; outside カード決済, プッシュ通知（2）, 分析基盤（3） |
| Arrows shown without words                                   | 5                        | 0 (18 of 18 with words)                                                        |
| Empty parentheses or a note list in a sentence (31 pages)    | the note of the CDN      | 0                                                                              |
| Paragraphs of システムの構成 on the overview, sentences each | 1                        | 8, two sentences or more each                                                  |
| Features of operators in the list of the overview            | 4                        | 0; under their heading in the contents                                         |
| Headings of the overview twice                               | 主な機能                 | none                                                                           |
| Pages of flows / features graded in a browser                | 1 / 1                    | 8 / 16                                                                         |

The drawing a reader is shown keeps 15 boxes outside the supporting parts, and the first screen of
the overview still answers 4 of 4 questions (785 characters).

## Open to revisit

1. **Who uses the service is a list of words.** A client named for a product (Akamai, an app's own
   name) with nothing of a person or a screen in it is drawn as a system outside.
2. **What goes along an arrow without words is a guess by its layers**, drawn as one.
