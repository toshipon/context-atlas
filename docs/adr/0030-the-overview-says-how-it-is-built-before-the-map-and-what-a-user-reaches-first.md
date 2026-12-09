---
id: adr-0030
date: 2026-11-28
---

# ADR 0030: The Overview says how the system is built before the map, and what a user reaches first

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  adds a field to the data document of the explorer (decision 3) and changes the rule of ADR 0029
  that joins documents into one feature (decision 2).
- Date: 2026-11-28
- Builds on: ADR 0029 (the big picture, features as records, the Overview graded), ADR 0027
  (sections, components, explanations), ADR 0022 (the Overview stays the same size), ADR 0019
  (the explorer speaks English and Japanese).

## Context

After ADR 0029, the explorer was reviewed on the owner's project by looking at it, with the
rubric of ADR 0029 (can a newcomer say in three minutes what the service is, who uses it, its
main features and roughly how it is built?). What the service is, who uses it and its main
features passed. What remained, in the order it mattered:

1. **How it is built was buried.** After the summary came some fifty cards of features, and only
   then the components and the flows.
2. **The map mixed what a user does with how the system is built**: cards of 非機能, インフラ,
   コア機能, 技術, UIUX, API and MODULE among those of アプリ, 決済 and 管理画面, each card several
   lines long.
3. **Noise at the top**: the counts of records before the summary; sentences of the summary on
   how the documents repository is built (make, pandoc, SharePoint); "入口 0 件、部分 0 件" on
   every card; English the command line writes ("Project described by …") for a README with no
   paragraph, in the Japanese page.
4. **Features that look like one**: `動作保証端末とブラウザのスペック一覧` and `…調査`,
   `Pyバックエンド` and `バックエンド`.

As before, the owner's project was not read here: each was reproduced on the synthetic
big-picture fixture, which gains a line of its README on rendering with pandoc to SharePoint and
two pairs of documents of the category `技術` named as the owner's were.

## Decisions

### 1. The summary of the project is given nothing of how a repository is built and kept

The planner of ADR 0029 gave a README at the top as its title section, which spans the whole
file: everything under 使い方 came with it. Now (`internal/agent/roles.go`, `plan.go`) a README
at the top is given as its opening (the title and the paragraph under it) and each of its other
parts; a part whose heading, or a heading above it below the title, says how to use, build, set
up, lay out or contribute to the repository (使い方, ビルド, 環境構築, フォルダ構成, ライセンス, usage,
build, setup, getting started, contributing...) is not given to the summary of the project. The
heading is read, never the text. On the fixture the excerpts held 6 terms of upkeep and now hold
none, with all 14 facts of the rubric still held.

### 2. Requirements and a design whose names share a stem are one feature

ADR 0029 joined a design named for a longer name to the feature its name began with, when the
design had no requirements of its own. Now a longer name that **begins or ends** with a shorter
one is of that feature when the two are its requirements and its design: a design where the
shorter has requirements (`Pyバックエンド` designs `バックエンド`), or requirements where the
shorter has only a design (`動作保証端末とブラウザのスペック一覧調査` specifies
`動作保証端末とブラウザのスペック一覧`). The feature is named by the shorter and keeps the documents of
both. Two names that both have requirements, or both only a design, stay apart. On the fixture:
19 features found and 17 right before, 17 of 17 after.

### 3. Who a category is for is in the table, and the explorer is handed the order

`domainfeatures.Rules` gains two lists: words of categories a user reaches, in the order the map
shows them (アプリ, 決済, カード, プロセッサー, 管理画面, 認証, ..., app, payment, billing, admin,
auth, ...), and words of categories of how the system is built (技術, コア, モジュール, データ,
バッチ, ..., tech, core, module, data, ...), to which the cross-cutting categories and the words of
a foundation count too. A word in ASCII is matched as a word of the category (`mapping` is not
`app`); another, where it stands in it. A user-facing word wins: `決済API` is for a user. A
category of neither is `other`.

`featureRules` of a source adds `userFacingCategories`, which come **first, in their order**, and
`technicalCategories`. Nothing is taken away from the table.

The records do not change. `atlas explore` and `atlas export` add `featureCategories` to the data
document: each category with its audience and its count of features, those of `user` first in
the order of the table, then `other`, then `technical`, each the categories of most features
first (`docs/explorer-contract.md`). This is how `environments` came from the configuration
(ADR 0025): the command line, which has the table, decides; the explorer shows. A document
written before has no such field, and the explorer orders as it did.

### 4. The Overview

With features:

- the head is the name of the page alone; the sources and the counts of records move to
  **インデックスについて** (about the index) near the end, on every Overview;
- after the summary and what the READMEs say comes **おおまかな構成**: a line for each part of
  the largest environment, from where a request enters to what supports the rest (the columns
  of the drawing, the last two as one: at most five lines), naming its components, and the
  drawing of them small, linking to the whole. The lines are records listed, not sentences
  written; the full section of components and flows follows the map as before;
- the map shows the categories of `user` and `other` as cards, and folds those of `technical`
  and the foundations under **技術・非機能の文書** (a closed `details`);
- a card is its name, the first sentence of its generated description when there is one (as an
  inference, with its citations), and one line of what it has that leaves out what it has none
  of; the rest is folded under 詳しく;
- a project whose README says nothing of what it is for shows "記録なし" with what to write, in
  the language of the page; the description the command line wrote in its place is not shown.

Without features the order is as before, but for the head and インデックスについて.

### 5. The layout is checked in a browser

`checkLayout` (`tests/e2e/overview.ts`) measures what the browser draws: how it is built starts
within one screen below the summary; the summary of the service (what a model wrote and what the
READMEs say) holds none of the terms of upkeep the rubric names; every card of a feature a user
reaches comes before every card the rubric names as technical (or, without a rubric, that the
explorer marks so). The e2e test holds the fixture to the three, with and without the fake's
summary, and `pnpm overview:check` prints them for any explorer file. With the binary of `main`
on the same fixture two of the three fail (how it is built 5,349 px below the summary; technical
cards mixed in); on this branch all pass, and the grade of ADR 0029 stays 4 of 4.

## What other work has to know

- `entityLine` takes what to show in place of the description; `projectLine` shows a project.
  `componentDiagram` takes the name of its marker, so that two drawings on a page share no ID.
  `sentenceBody` is one sentence of an explanation with its citations.
- The words `features.summaryLine` take the counts a card has, already worded.
- `featureRulesOf` in the command line is the table of every source that asks for features; the
  pipeline and `atlas explore` both use it.
- The explorer page and its recorded size and hashes were written again; the data documents of
  the big-picture and multicloud fixtures were written again.

## Open to revisit

1. **The words of the table are guesses of what a team calls its categories.** A project that
   calls a user-facing category by another word shows it among `other` (not folded) until
   `userFacingCategories` names it; one whose technical category is named otherwise shows it
   unfolded.
2. **Users on a card come from generated text only.** What a document says of who uses a
   feature is text, which the features domain never reads; without `atlas summarize`, a card
   says what it has, not who uses it.
3. **`atlas features` and the Markdown export still order by the name of the category.** They
   could take the same order.
4. **The Overview without features** still puts the project's capabilities and parts before the
   architecture (5,843 px below the summary on the fixture without features).
5. **The fake cannot show upkeep in a summary**; the check of the summary in a browser is a guard
   for a real model, measured here on the excerpts.
