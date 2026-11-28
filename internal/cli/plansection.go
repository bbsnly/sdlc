package cli

import (
	"bytes"
	"cmp"
	"strings"

	"github.com/bbsnly/sdlc/internal/model"
	"github.com/bbsnly/sdlc/internal/store"
)

// findingsHeading is the one section of PLAN.md a design review's subject
// leaves out (US-128 AC-6): where each review finding landed, which the plan
// is revised to say after every round, and which on its own changes nothing a
// design reviewer approved.
const findingsHeading = "## Where each finding landed"

// planLine is one line of a plan: its bytes, from start to end with its line
// ending, and its text without it.
type planLine struct {
	start, end int
	text       string
}

// planLines cuts content into lines where CommonMark does: at a line feed, a
// carriage return, or the two together. Cut at line feeds alone, one line
// holding lone carriage returns passed as a cross-reference while it rendered
// as a heading and a paragraph of plan (red-team F-8 of the design review).
func planLines(content []byte) []planLine {
	var out []planLine
	start := 0
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '\n':
			out = append(out, planLine{start, i + 1, string(content[start:i])})
			start = i + 1
		case '\r':
			end := i + 1
			if end < len(content) && content[end] == '\n' {
				end++
			}
			out = append(out, planLine{start, end, string(content[start:i])})
			start, i = end, end-1
		}
	}
	if start < len(content) {
		out = append(out, planLine{start, len(content), string(content[start:])})
	}
	return out
}

// headingLevel is the level of an ATX heading line, 0 where it is none.
func headingLevel(text string) int {
	t := strings.TrimLeft(text, " ")
	if len(text)-len(t) > 3 {
		return 0
	}
	n := 0
	for n < len(t) && t[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || (n < len(t) && t[n] != ' ' && t[n] != '\t') {
		return 0
	}
	return n
}

// isFence reports whether a line opens or closes a fenced block.
func isFence(text string) bool {
	t := strings.TrimLeft(text, " ")
	return len(text)-len(t) <= 3 && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"))
}

// planSection is one section of a plan, from its heading to the next heading
// of level 1 or 2 outside a fence: heading is the heading's text without its
// marks, "" for what comes before the first, and lines are its own.
type planSection struct {
	heading    string
	findings   bool
	start, end int
	lines      []planLine
}

// planSections cuts a plan into its level-1 and level-2 sections, fences
// read so that a heading inside one is text.
func planSections(lines []planLine) []planSection {
	var out []planSection
	current := planSection{}
	fenced := false
	for _, l := range lines {
		if isFence(l.text) {
			fenced = !fenced
		}
		if level := headingLevel(l.text); !fenced && (level == 1 || level == 2) {
			if current.heading != "" || len(current.lines) > 0 {
				out = append(out, current)
			}
			current = planSection{
				heading:  strings.TrimSpace(strings.Trim(strings.TrimSpace(l.text), "#")),
				findings: l.text == findingsHeading,
				start:    l.start,
			}
		}
		current.lines = append(current.lines, l)
		current.end = l.end
	}
	if current.heading != "" || len(current.lines) > 0 {
		out = append(out, current)
	}
	return out
}

// The reasons a findings section is kept in what a design review is of.
const (
	keptTwice        = "it appears more than once"
	keptFenced       = "its heading is inside a fenced block"
	keptMoreThanRefs = "it holds more than cross-references"
)

// planSubject is what a design review of the plan is of: content less the
// findings section, from its heading to the next heading of level 1 or 2
// outside a fence, or the end. Where the section cannot be told for certain,
// or holds anything but cross-references, it is kept, and kept says why: a
// heading, a paragraph or a fence there reads as plan, and left out it would
// be plan nobody reviewed (red-team F-1, security F-5).
func planSubject(content []byte) (subject []byte, kept string) {
	lines := planLines(content)
	fenced, inFence := false, false
	for _, l := range lines {
		if isFence(l.text) {
			fenced = !fenced
		} else if fenced && l.text == findingsHeading {
			inFence = true
		}
	}
	sections := planSections(lines)
	var found []planSection
	for _, sec := range sections {
		if sec.findings {
			found = append(found, sec)
		}
	}
	switch {
	case len(found) == 0 && !inFence:
		return content, ""
	case inFence:
		return content, keptFenced
	case len(found) > 1:
		return content, keptTwice
	}
	sec := found[0]
	for _, l := range sec.lines[1:] {
		if strings.TrimSpace(l.text) != "" && !crossReference(l.text, sections) {
			return content, keptMoreThanRefs
		}
	}
	return append(bytes.Clone(content[:sec.start]), content[sec.end:]...), ""
}

// crossReference reports whether a line of the findings section is one: an
// optional list mark, an optional reviewer's name, a finding's id, a colon,
// and where it landed, which starts with a step, the word declined, or one of
// the plan's own headings (security F-8). Nothing else is said there.
func crossReference(text string, sections []planSection) bool {
	t := strings.TrimSpace(text)
	for _, mark := range []string{"- ", "* "} {
		t = strings.TrimPrefix(t, mark)
	}
	head, where, ok := strings.Cut(t, ": ")
	if !ok || strings.ContainsFunc(t, func(r rune) bool { return r < ' ' && r != '\t' }) {
		return false
	}
	words := strings.Fields(head)
	if len(words) == 0 || len(words) > 2 || !isFindingID(words[len(words)-1]) {
		return false
	}
	if len(words) == 2 && !roleName(words[0]) {
		return false
	}
	where = strings.ToLower(strings.TrimSpace(where))
	if strings.HasPrefix(where, "declined") || startsWithStep(where) {
		return true
	}
	for _, sec := range sections {
		if h := strings.ToLower(sec.heading); h != "" && !sec.findings && strings.HasPrefix(where, h) {
			return true
		}
	}
	return false
}

func isFindingID(word string) bool {
	digits, ok := strings.CutPrefix(word, "F-")
	return ok && digits != "" && strings.Trim(digits, "0123456789") == ""
}

func roleName(word string) bool {
	return strings.Trim(word, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

// startsWithStep reports whether where starts by naming a step: "step 3" or
// "steps 3 and 4".
func startsWithStep(where string) bool {
	for _, lead := range []string{"step ", "steps "} {
		if rest, ok := strings.CutPrefix(where, lead); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return true
		}
	}
	return false
}

// planChanges is the sections of the plan added, removed or changed between
// was and now, by heading, the findings section left out unless it is kept in
// the subject, where it is named with why (human-advocate F-9).
func planChanges(was, now []byte) []string {
	before := sectionBodies(was)
	after := sectionBodies(now)
	_, keptWas := planSubject(was)
	_, keptNow := planSubject(now)
	var out []string
	name := func(sec namedSection) string {
		if sec.findings {
			return sec.heading + " (kept in what is reviewed: " + cmp.Or(keptNow, keptWas) + ")"
		}
		if sec.heading == "" {
			return "(before the first heading)"
		}
		return sec.heading
	}
	seen := map[string]bool{}
	for _, sec := range after {
		seen[sec.key] = true
		old, ok := findSection(before, sec.key)
		if (!ok || old.body != sec.body) && (!sec.findings || keptNow != "" || keptWas != "") {
			out = append(out, name(sec))
		}
	}
	for _, sec := range before {
		if !seen[sec.key] && (!sec.findings || keptNow != "" || keptWas != "") {
			out = append(out, name(sec))
		}
	}
	return out
}

// namedSection is a section by a key that tells two of one heading apart.
type namedSection struct {
	key, heading, body string
	findings           bool
}

func sectionBodies(content []byte) []namedSection {
	var out []namedSection
	count := map[string]int{}
	for _, sec := range planSections(planLines(content)) {
		count[sec.heading]++
		out = append(out, namedSection{
			key: sec.heading + "\x00" + strings.Repeat("+", count[sec.heading]), heading: sec.heading,
			body: string(content[sec.start:sec.end]), findings: sec.findings,
		})
	}
	return out
}

func findSection(sections []namedSection, key string) (namedSection, bool) {
	for _, sec := range sections {
		if sec.key == key {
			return sec, true
		}
	}
	return namedSection{}, false
}

// designReviewStands reports whether a design review stands for the plan as
// it is, whose whole-file hash is subject, and where it does not, the sections
// changed since. It stands where the plan is byte for byte what was reviewed,
// as before, and where the kept revision it was stamped with differs from the
// plan only in the findings section (AC-6). The revisions stay keyed by the
// whole file, so `sdlc artifact diff plan --since` still diffs from the bytes
// the reviewer read. A review whose revision was not kept falls back to the
// whole file, and is stale as it always was.
func designReviewStands(s *store.Store, id string, latest model.Review, subject string) (stands bool, changed []string) {
	if latest.Subject == subject {
		return true, nil
	}
	if !store.IsPlanRevision(latest.Subject) {
		return false, nil
	}
	reviewed, err := s.PlanRevision(id, latest.Subject)
	if err != nil {
		return false, nil
	}
	plan, ok := model.FindArtifact("plan")
	if !ok {
		return false, nil
	}
	current, err := currentPlan(s, id, plan)
	if err != nil {
		return false, nil
	}
	was, keptWas := planSubject(reviewed)
	now, keptNow := planSubject(current)
	if keptWas == "" && keptNow == "" && bytes.Equal(was, now) {
		return true, nil
	}
	return false, planChanges(reviewed, current)
}
