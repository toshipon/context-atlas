package cli

import (
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
)

// ---------------------------------------------------------------------------------------------
// The conditions to look at a decision again, and what changed under them (ADR 0192)
// ---------------------------------------------------------------------------------------------

// runSide is the index on one side of a run, with the values it states of its settings.
type runSide struct {
	index  *core.Index
	values map[string]query.SettingValue
}

// followed is an index as the conditions of its decision records are held to it.
type followed struct {
	runSide
	abouts       []domaindocs.RevisitAbout
	entities     map[string]*core.Entity
	claims       map[string]*core.Claim
	about        map[string][]string // entity -> the claims about it that state a value
	parts, reads map[string][]string
	replacedBy   map[string]string
	hashes       map[string]string
	places       map[string]string
}

func follow(side runSide) followed {
	index := side.index
	out := followed{runSide: side, entities: map[string]*core.Entity{}, claims: map[string]*core.Claim{}, about: map[string][]string{},
		parts: map[string][]string{}, reads: map[string][]string{}, replacedBy: map[string]string{}, hashes: map[string]string{}, places: map[string]string{}}
	out.abouts = domaindocs.RevisitAbouts(core.ExtractionResult{Evidence: index.Evidence, Entities: index.Entities, Relationships: index.Relationships, Claims: index.Claims})
	if len(out.abouts) == 0 {
		return out
	}
	for i := range index.Evidence {
		evidence := &index.Evidence[i]
		out.hashes[evidence.ID] = evidence.ContentHash
		out.places[evidence.ID] = placeOf(evidence)
	}
	for i := range index.Entities {
		out.entities[index.Entities[i].ID] = &index.Entities[i]
	}
	for i := range index.Claims {
		claim := &index.Claims[i]
		out.claims[claim.ID] = claim
		if len(claim.SubjectIDs) == 0 {
			continue
		}
		subject := claim.SubjectIDs[0]
		_, isValue := out.values[claim.ID]
		// A constant of the code states its value as a setting does (ADR 0176) and is none.
		if !isValue && claim.ID == "claim:"+subject+"/value" && claim.Status == core.ConfirmedFact {
			if value, stated := query.StatedValue(claim.Statement); stated && !strings.Contains(value, query.RedactedMarker) {
				at := ""
				if len(claim.EvidenceIDs) > 0 {
					at = out.places[claim.EvidenceIDs[0]]
				}
				name := subject
				if entity := out.entities[subject]; entity != nil {
					name = entity.Name
				}
				out.values[claim.ID], isValue = query.SettingValue{ClaimID: claim.ID, At: at, Setting: name, Value: value}, true
			}
		}
		if isValue {
			out.about[subject] = append(out.about[subject], claim.ID)
		}
	}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		from, to := out.entities[edge.From], out.entities[edge.To]
		switch {
		case edge.Type == "supersedes":
			out.replacedBy[edge.To] = edge.From
		case from == nil || to == nil:
		case edge.Type == "part_of" && (from.Type == "configuration" || from.Type == "code:constant"):
			out.parts[edge.To] = append(out.parts[edge.To], edge.From)
		case (edge.Type == "references" || edge.Type == "depends_on") && from.Type == "configuration" && to.Type == "configuration":
			out.reads[edge.From] = append(out.reads[edge.From], edge.To)
		}
	}
	return out
}

func placeOf(evidence *core.Evidence) string {
	place := evidence.Locator.Path
	if evidence.Locator.Lines != nil {
		place += ":" + number(evidence.Locator.Lines.Start)
	}
	return place
}

// under is an entity, the settings that are part of it and the settings those read: a value is
// often set through a variable, and that in a file of values.
func (f followed) under(target string) []string {
	out := append([]string{target}, f.parts[target]...)
	for i := 0; i < len(out); i++ {
		for _, next := range f.reads[out[i]] {
			if !slices.Contains(out, next) {
				out = append(out, next)
			}
		}
	}
	return out
}

// valuesOf are the claims of the values under an entity.
func (f followed) valuesOf(target string) []string {
	var out []string
	for _, id := range f.under(target) {
		out = append(out, f.about[id]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// said is what a claim states: a value, or the status of a decision record.
func (f followed) said(claimID string) (query.SettingValue, bool) {
	if value, ok := f.values[claimID]; ok {
		return value, true
	}
	claim := f.claims[claimID]
	if claim == nil {
		return query.SettingValue{}, false
	}
	status, ok := strings.CutPrefix(claim.Statement, "Recorded status: ")
	if !ok {
		return query.SettingValue{}, false
	}
	at := ""
	if len(claim.EvidenceIDs) > 0 {
		at = f.places[claim.EvidenceIDs[0]]
	}
	return query.SettingValue{ClaimID: claimID, At: at, Setting: "status", Value: strings.TrimSuffix(status, ".")}, true
}

// unsaid says that the index still has what a value was of and states no value of it: it may be
// one that is withheld now, so what it was is not said either.
func (f followed) unsaid(claimID string) bool {
	if _, is := f.said(claimID); is {
		return false
	}
	of := strings.TrimPrefix(claimID, "claim:")
	at := strings.LastIndexByte(of, '/')
	return at > 0 && f.entities[of[:at]] != nil
}

// judgedAgain are the changes an earlier run kept, without their values when other rules said
// then what a secret is: a value those let through may be one now (ADR 0099, decision 8).
func judgedAgain(kept []query.Revisit, rules string) []query.Revisit {
	if rules == pipeline.SecretRulesVersion {
		return kept
	}
	out := slices.Clone(kept)
	for i := range out {
		if out[i].Kind == query.RevisitValue {
			out[i].From, out[i].To, out[i].Withheld = "", "", true
		}
	}
	return out
}

func isDecision(target string) bool { return strings.HasPrefix(target, "decision:") }

// lines are the evidence that is an entity: of a decision record what was decided, of anything
// else the lines it stands on.
func (f followed) lines(target string) []string {
	if isDecision(target) {
		if decided := f.claims["claim:"+target+"/decision"]; decided != nil {
			return decided.EvidenceIDs
		}
		return nil
	}
	if entity := f.entities[target]; entity != nil {
		return entity.EvidenceIDs
	}
	return nil
}

// mark is a hash of the lines of an entity, or empty when it cannot be told whether they change
// (a secret was detected in them, ADR 0189).
func (f followed) mark(target string) string {
	lines := f.lines(target)
	if len(lines) == 0 {
		return ""
	}
	return query.KeyedHash([]byte("run"), f.hashes, lines)
}

// changesUnder is what changed of one entity from one index to the next: its values, else its
// lines. A value that is withheld is said to have changed and not to what.
func changesUnder(before, after followed, target string) []query.Revisit {
	var out []query.Revisit
	claims := append(before.valuesOf(target), after.valuesOf(target)...)
	if isDecision(target) {
		claims = append(claims, "claim:"+target+"/status")
	}
	slices.Sort(claims)
	claims = slices.Compact(claims)
	var came []query.Revisit
	for _, id := range claims {
		old, was := before.said(id)
		now, is := after.said(id)
		one := query.Revisit{Kind: query.RevisitValue, Target: target, Part: id, At: now.At, Setting: now.Setting, From: old.Value, To: now.Value}
		if !is {
			one.At, one.Setting = old.At, old.Setting
		}
		switch {
		case old.Withheld || now.Withheld:
			if was && is && old.Hash != now.Hash && old.Hash != "" && now.Hash != "" {
				one.From, one.To, one.Withheld, one.Mark = "", "", true, old.Hash
				out = append(out, one)
			}
		case was && is && old.Value != now.Value:
			out = append(out, one)
		case after.unsaid(id) || before.unsaid(id):
			one.From, one.To, one.Withheld = "", "", true
			came = append(came, one)
		case was != is:
			came = append(came, one)
		}
	}
	// A setting that reads another variable now brings the values of that one with it: they are
	// said only where no value itself changed.
	if len(out) == 0 {
		out = came
	}
	if by := after.replacedBy[target]; by != "" && before.replacedBy[target] == "" {
		out = append(out, query.Revisit{Kind: query.RevisitReplaced, Target: target, To: strings.TrimPrefix(by, "decision:")})
	}
	if len(out) > 0 {
		return out
	}
	// The line of a setting whose value is known says nothing the value does not.
	if entity := after.entities[target]; entity.Type == "configuration" && len(after.about[target]) > 0 {
		return nil
	}
	if old, now := before.mark(target), after.mark(target); old != now && old != "" && now != "" {
		out = append(out, query.Revisit{Kind: query.RevisitLines, Target: target, At: after.places[after.lines(target)[0]], Mark: old})
	}
	return out
}

// still says whether a change an earlier run found still stands: what it was is not what it is
// again. The change comes back as it is now.
func (f followed) still(one query.Revisit, targets []string) (query.Revisit, bool) {
	switch one.Kind {
	case query.RevisitGone:
		return one, len(targets) == 0
	case query.RevisitReplaced:
		return one, f.replacedBy[one.Target] != ""
	case query.RevisitLines:
		now := f.mark(one.Target)
		return one, slices.Contains(targets, one.Target) && now != one.Mark
	}
	if !slices.Contains(targets, one.Target) {
		return one, false
	}
	now, is := f.said(one.Part)
	// Told before what the condition no longer reads is left out: a value is withheld wherever it is.
	withheld := now.Withheld || f.unsaid(one.Part)
	if is && !slices.Contains(f.valuesOf(one.Target), one.Part) && !isDecision(one.Target) {
		now, is = query.SettingValue{}, false
	}
	switch {
	case one.Withheld:
		// Without a hash of what it was, only a person can take it off.
		return one, one.Mark == "" || !is || now.Hash != one.Mark
	case withheld:
		one.From, one.To, one.Withheld = "", "", true
		return one, true
	case now.Value == one.From:
		return one, false
	}
	one.To = now.Value
	if is {
		one.At = now.At
	}
	return one, true
}

// revisitsOfRun are the changes that may touch the conditions of decision records after a run:
// what the run changed under a condition that was there before it, and what earlier runs found
// that still stands. A change leaves the list when what changed is changed back, when the record
// is superseded, and when the entry of the condition is written again: any edit of its lines, a
// comment that says when it was looked at among them, is how a person takes it off.
func revisitsOfRun(previous []query.Revisit, before, after runSide) []query.Revisit {
	if before.index == nil || after.index == nil || before.values == nil || after.values == nil {
		return nil
	}
	now := follow(after)
	if len(now.abouts) == 0 {
		return nil
	}
	old := follow(before)
	var out []query.Revisit
	for _, about := range now.abouts {
		// The same condition before the run: the same lines of the same record, wherever they stood.
		var was *domaindocs.RevisitAbout
		hash := query.KeyedHash([]byte("run"), now.hashes, about.EvidenceIDs)
		for i := range old.abouts {
			one := &old.abouts[i]
			if one.Record == about.Record && one.Name == about.Name && one.When == about.When && hash != "" &&
				query.KeyedHash([]byte("run"), old.hashes, one.EvidenceIDs) == hash {
				was = one
				break
			}
		}
		if was == nil {
			continue
		}
		known := map[string]bool{}
		for _, one := range previous {
			if one.ClaimID != was.ClaimID || one.About != about.Name {
				continue
			}
			known[one.Kind+"\n"+one.Target+"\n"+one.Part] = true
			if one, stands := now.still(one, about.Targets); stands {
				one.ClaimID = about.ClaimID
				out = append(out, one)
			}
		}
		var changes []query.Revisit
		if len(was.Targets) > 0 && about.Reason != "" && len(about.Targets) == 0 && !anyStays(was.Targets, now) {
			changes = []query.Revisit{{Kind: query.RevisitGone}}
		}
		for _, target := range about.Targets {
			if slices.Contains(was.Targets, target) {
				changes = append(changes, changesUnder(old, now, target)...)
			}
		}
		for _, one := range changes {
			if !known[one.Kind+"\n"+one.Target+"\n"+one.Part] {
				one.ClaimID, one.About = about.ClaimID, about.Name
				out = append(out, one)
			}
		}
	}
	return out
}

func anyStays(targets []string, in followed) bool {
	return slices.ContainsFunc(targets, func(id string) bool { return in.entities[id] != nil })
}

// revisitsOfSources are the conditions whose documents changed since the index was built: some
// evidence of what they hang on no longer reads as it did. stale is that evidence.
func revisitsOfSources(opened *openedIndex, stale map[string]bool) []query.Revisit {
	if len(stale) == 0 {
		return nil
	}
	now := follow(runSide{index: opened.index, values: query.SettingValues(opened.index, opened.graph, withholdsIn(opened.graph), []byte("run"))})
	var out []query.Revisit
	for _, about := range now.abouts {
		at := ""
		for _, target := range about.Targets {
			evidence := slices.Clone(now.lines(target))
			claims := now.valuesOf(target)
			if isDecision(target) {
				claims = append(claims, "claim:"+target+"/status")
			}
			for _, id := range claims {
				if claim := now.claims[id]; claim != nil {
					evidence = append(evidence, claim.EvidenceIDs...)
				}
			}
			for _, id := range evidence {
				if at == "" && stale[id] {
					at = now.places[id]
				}
			}
		}
		if at != "" {
			out = append(out, query.Revisit{ClaimID: about.ClaimID, About: about.Name, Kind: query.RevisitSource, At: at})
		}
	}
	return out
}

// revisitLines says the changes in text, under each condition as its record writes it.
func revisitLines(index *core.Index, revisits []query.Revisit) []string {
	statements := map[string]*core.Claim{}
	for i := range index.Claims {
		statements[index.Claims[i].ID] = &index.Claims[i]
	}
	text := []string{"Conditions to look at a decision again that may have been touched (" + number(len(revisits)) + "):"}
	last := ""
	for _, one := range revisits {
		if claim := statements[one.ClaimID]; claim != nil && one.ClaimID != last {
			text = append(text, "  "+strings.TrimPrefix(claim.SubjectIDs[0], "decision:")+", when: "+domaindocs.RevisitWhen(claim.Statement))
			last = one.ClaimID
		}
		text = append(text, "    "+one.Line())
	}
	return append(text, "  Whether a condition is met is not judged. Edit the lines of the entry in its record, a comment is enough, once you looked at it.")
}

func revisitJSON(revisits []query.Revisit, state bool) []any {
	out := make([]any, len(revisits))
	for i, one := range revisits {
		out[i] = one.JSON()
		if state {
			out[i] = one.StateJSON()
		}
	}
	return out
}
