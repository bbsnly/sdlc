package shellpolicy

import (
	"slices"
	"strings"
)

// Step 22 of US-127 reads every other name for git as git: an alias, a hash
// entry and a plain entry of an alias or command list are spliced in where
// they are used (renamedRuns). Any other change to such a list, and any
// mention of one the reading does not follow, leaves the hook unable to tell
// what a name on the line runs, so the git rules refuse every other command
// on the line, wherever it stands: a use written before the change runs the
// new meaning in a loop's next pass, a function called later or a trap. The
// tables here are read in the change walk's one pass over the line.

// The families of change, which say why and what to do.
const (
	familyBash   = iota // BASH_CMDS and BASH_ALIASES
	familyZsh           // zsh's lower-case lists
	familyFunc          // a BASH_FUNC_ function handed to a child bash
	familyKey           // a key form the hook does not read
	familyName          // a list only named, as in a message
	familySecond        // text the shell expands a second time
)

// tableChange is one change step 22 does not substitute.
type tableChange struct {
	verb, table, key string
	family           int
	every            bool
	// run is the index of the run that made it, -1 for one the text shows.
	run int
	// why and route are a second expansion's own.
	why, route string
	// callback is set for the change a mapfile or readarray run makes
	// with its own `-C` operand (D-28).
	callback bool
	// expansion is set for a change an assigning `${…}` in the run's words
	// makes, which excepts the run only as exception 3 says, not as the
	// change's own: `g -c "x.y=${BASH_CMDS[g]:=…}" init proto` renames g.
	expansion bool
}

// unheldValue is a code list's entry given a value the walk does not hold.
type unheldValue struct{ verb, entry string }

// unreadTables is step 22's part of a change walk.
type unreadTables struct {
	at int
	// line is the whole command, here-documents included, which D-28's
	// structural test reads.
	line    string
	changes []tableChange
	// subst counts the entries of each list the reading splices in, which a
	// mention of the list's name is not.
	subst map[string]int
	// named counts each list's name where the shell takes it as a parameter.
	named map[string]int
	// defaults are the defaults of assigning expansions to a code list, read
	// as that entry's value where they stand (security F-26).
	defaults []string
	// unheld are the names a code list's entry gives a value the walk does
	// not hold, and every the same for a key the shell makes (F-29, F-34).
	unheld map[string]unheldValue
	every  *unheldValue
	// expandsAgain is the second expansion the text shows, if any.
	expandsAgain *tableChange
}

func (t *unreadTables) unread(c tableChange) { t.changes = append(t.changes, c) }

// zshTables are zsh's lists that map a name to what runs.
var zshTables = []string{
	"commands", "functions", "dis_functions", "functions_source", "dis_functions_source", "aliases",
	"dis_aliases", "galiases", "dis_galiases", "saliases", "dis_saliases",
}

// valueWriters are the builtins that give the operands they name a value the
// line does not write out: read and its like, and zsh's module builtins.
var valueWriters = map[string]bool{
	"read": true, "vared": true, "getln": true, "getopts": true, "zstyle": true, "zformat": true,
	"strftime": true, "sysread": true, "zparseopts": true, "zregexparse": true, "zsocket": true,
	"ztcp": true, "zselect": true, "zsystem": true,
}

// scanText reads what a reading's text shows that no run does: bash's list
// names anywhere, quoted or not, zsh's where the shell takes them as a
// parameter outside single quotes, a BASH_FUNC_ function, and zsh's (e) and
// % flags, which expand a value a second time.
func (t *unreadTables) scanText(text string, flags flagLists) {
	if !strings.ContainsAny(text, "BcfasP(") && !strings.ContainsAny(t.line, "BcfasP(") {
		return
	}
	t.named = map[string]int{}
	for _, name := range []string{"BASH_CMDS", "BASH_ALIASES"} {
		t.named[name] = strings.Count(text, name)
	}
	if i := strings.Index(text, "BASH_FUNC_"); i >= 0 {
		end := i + strings.IndexAny(text[i:]+" ", " \t\n'\"=;")
		t.unread(tableChange{table: text[i:end], family: familyFunc, every: true, run: -1})
	}
	for _, name := range zshTables {
		t.named[name] = zshPlaces(text, name)
	}
	// A here-document's body is not in the reading's text, and a mention
	// there, `${BASH_CMDS[g]:=…}` given to `:`, is a mention all the same
	// (arbiter F-9).
	if t.line != "" && t.line != text {
		for _, name := range []string{"BASH_CMDS", "BASH_ALIASES"} {
			t.named[name] += max(0, strings.Count(t.line, name)-strings.Count(text, name))
		}
		for _, name := range zshTables {
			t.named[name] += max(0, zshPlaces(t.line, name)-zshPlaces(text, name))
		}
	}
	t.expandsAgain = flags.again
}

// zshPlaces counts where text names a zsh list as the shell takes a
// parameter, outside single quotes: `NAME[`, `$NAME`, `${NAME`, `${` with one
// of `#+=~^!` before the name, and `${(flags)NAME`. A word in a message,
// `git commit -m 'update commands'`, is none of these.
func zshPlaces(text, name string) int {
	n := 0
	for i := 0; ; {
		k := strings.Index(text[i:], name)
		if k < 0 {
			return n
		}
		at, end := i+k, i+k+len(name)
		i = end
		if quotedAt(text, at) || at > 0 && nameByte(text[at-1]) || end < len(text) && (nameByte(text[end]) || text[end] == '_') {
			continue
		}
		before := strings.TrimRight(text[:at], "#+=~^!")
		switch {
		case end < len(text) && text[end] == '[',
			strings.HasSuffix(text[:at], "$"),
			strings.HasSuffix(before, "${"),
			strings.HasSuffix(before, ")") && strings.LastIndex(before, "${(") > strings.LastIndexAny(before[:len(before)-1], ")}"):
			n++
		}
	}
}

// quotedAt reports whether the byte at i stands in single quotes.
func quotedAt(text string, i int) bool {
	in := false
	for j := 0; j < i; j++ {
		switch text[j] {
		case '\\':
			if !in {
				j++
			}
		case '\'':
			in = !in
		}
	}
	return in
}

// flagLists is what the one forward scan of a reading's `${(…)` flag lists
// finds (perf F-9, F-12): the first second expansion they show, and where
// each list that opens at a `(` closes, which tildePrefix reads. Read to the
// first `)` instead, `${(l:):)~x}` hid the `~` after the list's real close.
type flagLists struct {
	again   *tableChange
	closers map[int]int
}

// scanFlags finds zsh's (e) flag or a % among a `${(…)` flag list, skipping
// each delimited argument to its closer or to the next `${(`. An `(P)`
// assigning through `${:-NAME}` names NAME; any other assigning `(P)` may name
// any list. A flag list or argument with no closer counts too, and ends the
// scan, its list closing at the end of the text.
func scanFlags(text string) flagLists {
	f := flagLists{closers: map[int]int{}}
	for i := strings.Index(text, "${("); i >= 0; {
		j, closed := f.list(text, i+3)
		if !closed {
			f.closers[i+2] = len(text)
			return f
		}
		f.closers[i+2] = j
		next := strings.Index(text[j:], "${(")
		if next < 0 {
			break
		}
		i = j + next
	}
	return f
}

// list reads one flag list from j, just after its `(`, to the `)` that
// closes it, and whether one does.
func (f *flagLists) list(text string, j int) (int, bool) {
	for ; j < len(text); j++ {
		c := text[j]
		switch {
		case c == ')':
			return j, true
		case c == 'e':
			f.second("this line expands text a second time (zsh's `(e)` flag)")
		case c == '%':
			f.second("this line expands text a second time (zsh's `%` flag, as a prompt)")
		case c == 'P' && strings.HasPrefix(text[j+1:], ")") && pAssigns(text[j+2:]):
			f.second("this line assigns through zsh's `(P)` flag, to a name the hook cannot read")
		case strings.IndexByte("lrjsZ_gI", c) >= 0 && j+1 < len(text):
			// A delimited argument: skipped to its closer, or to the next
			// `${(`, whichever comes first.
			end := strings.IndexByte(text[j+2:], qualifierCloser(text[j+1]))
			next := strings.Index(text[j+2:], "${(")
			if end < 0 || next >= 0 && next < end {
				f.second("this line has a zsh flag list whose argument does not close")
				return len(text), false
			}
			j += 2 + end
		}
	}
	f.second("this line has a zsh flag list that does not close")
	return len(text), false
}

// second notes the first second expansion the flag lists show.
func (f *flagLists) second(why string) {
	if f.again == nil {
		f.again = &tableChange{family: familySecond, every: true, run: -1, why: why, route: expandAgainRoute}
	}
}

// pAssigns reports whether what follows `(P)` assigns, other than through a
// name written out as `${:-NAME}`.
func pAssigns(rest string) bool {
	if strings.HasPrefix(rest, "${:-") {
		return false
	}
	inside, _, closed := strings.Cut(rest, "}")
	if !closed {
		return true
	}
	_, after, _ := strings.Cut(inside, ":")
	return strings.HasPrefix(":"+after, "::=") || strings.HasPrefix(":"+after, ":=") ||
		strings.Contains(inside, "=")
}

// assigned reads one assignment: a plain entry of a list with a plain key and
// `=`, or a list literal with only plain keys, is spliced in, and counted;
// any other is a change step 22 does not read. Under the declare family an
// entry is not spliced. An assignment to PS4 is text bash expands again.
func (t *unreadTables) assigned(r ran, a assignment) {
	if a.name == "PS4" {
		t.unread(tableChange{family: familySecond, every: true, run: t.at,
			why: "this line expands text a second time (`PS4` under `set -x`)", route: expandAgainRoute})
		return
	}
	if !commandTable(a.name) {
		return
	}
	declared := len(r.words) > 0 && declareFamily(base(r.words[0]))
	switch {
	case declared:
		t.declaredChange(r, base(r.words[0]), a)
	case a.indexed && !a.appends && plainKey(a.subscript):
		t.subst[a.name]++
	case !a.indexed && a.value == "" && r.literal != "" && plainLiteral(r.literal):
		t.subst[a.name]++
	case a.indexed:
		t.unread(tableChange{table: a.name, key: a.subscript, family: familyKey, run: t.at,
			verb: a.name + "[" + a.subscript + "]" + map[bool]string{true: "+=", false: "="}[a.appends]})
	default:
		t.unread(tableChange{verb: a.name + "=", table: a.name, every: true, run: t.at})
	}
}

// plainLiteral reports a list literal whose every key is plain and written
// with `=`, or zsh's pairs of plain keys and values.
func plainLiteral(literal string) bool {
	elements := literalWords(literal)
	if len(elements) > 0 && strings.HasPrefix(elements[0], "[") {
		for _, e := range elements {
			if a, ok := readAssignment("x" + e); !ok || !a.indexed || a.appends || !plainKey(a.subscript) {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(elements); i += 2 {
		if !plainKey(elements[i]) {
			return false
		}
	}
	return len(elements)%2 == 0
}

// literalWords is a list literal's elements as written, split on blanks
// outside quotes, substitutions and expansions. The lexer reads a
// substitution's words as a command of their own, ahead of the element that
// holds it, so `([x]=$(printf y) [s]='ls -l')` lexed to `printf` first.
func literalWords(literal string) []string {
	rs := []rune(literal)
	var out []string
	start := -1
	for j := 0; j <= len(rs); j++ {
		if j == len(rs) || rs[j] == ' ' || rs[j] == '\t' || rs[j] == '\n' {
			if start >= 0 {
				out = append(out, string(rs[start:j]))
				start = -1
			}
			continue
		}
		if start < 0 {
			start = j
		}
		switch r := rs[j]; {
		case r == '\\':
			j++
		case r == '\'' || r == '"' || r == '`':
			j = find(rs, j+1, r)
		case r == '$' && j+1 < len(rs) && (rs[j+1] == '(' || rs[j+1] == '{'):
			j = matching(rs, j+1)
		}
		// An unclosed quote or escape runs to the end, which ends the word.
		j = min(j, len(rs)-1)
	}
	return out
}

// declared reads an operand of the declare family: a list given a value,
// element or whole, is a change; a bare declaration gives no name.
func (t *unreadTables) declared(r ran, verb, word string, nameref bool) {
	if strings.HasPrefix(word, "-") {
		return
	}
	a, ok := readAssignment(word)
	// A nameref to a list is a change through another name, every name of
	// it where no key is written: `declare -n x=BASH_CMDS` names the table
	// and writes nothing yet.
	if target, key, indexed := strings.Cut(a.value, "["); ok && nameref && commandTable(target) {
		t.unread(tableChange{verb: verb + " -n", table: target, key: strings.TrimSuffix(key, "]"), every: !indexed,
			run: t.at})
		return
	}
	if !ok || !commandTable(a.name) || r.sets != nil && slices.Contains(r.sets, word) {
		return
	}
	t.declaredChange(r, verb, a)
}

// declaredChange notes a declare family's write to a list, which is not
// spliced in. A literal with only plain keys names those keys, one change
// each, and no other name: `declare -A BASH_ALIASES=([s]=sdlc)` changes what
// `s` runs, not what `declare` runs.
func (t *unreadTables) declaredChange(r ran, verb string, a assignment) {
	if a.indexed || a.value != "" || r.literal == "" || !plainLiteral(r.literal) {
		t.unread(tableChange{verb: verb, table: a.name, key: a.subscript, every: !a.indexed, run: t.at})
		return
	}
	for _, key := range literalKeys(r.literal) {
		t.unread(tableChange{verb: verb, table: a.name, key: key, run: t.at})
	}
}

// literalKeys are the keys of a list literal plainLiteral accepts.
func literalKeys(literal string) []string {
	elements := literalWords(literal)
	var keys []string
	if len(elements) > 0 && strings.HasPrefix(elements[0], "[") {
		for _, e := range elements {
			a, _ := readAssignment("x" + e)
			keys = append(keys, a.subscript)
		}
		return keys
	}
	for i := 0; i < len(elements); i += 2 {
		keys = append(keys, elements[i])
	}
	return keys
}

// operand reads a setting builtin's operand, as marked: a list or an entry
// of one is a change, and for a code list a value the walk does not hold; a
// name the shell makes may be any list (rule 4).
func (t *unreadTables) operand(verb, mark string) {
	name, rest, indexed := strings.Cut(mark, "[")
	key := strings.TrimSuffix(rest, "]")
	switch {
	case !writtenOut(name):
		t.unread(tableChange{verb: verb, table: name, every: true, run: t.at})
		return
	case !commandTable(name):
		return
	}
	every := !indexed || !plainKey(key)
	t.unread(tableChange{verb: verb, table: name, key: key, every: every, run: t.at})
	if !codeTable(name) {
		return
	}
	v := unheldValue{verb: verb, entry: mark}
	if every {
		if t.every == nil {
			t.every = &v
		}
		return
	}
	if _, ok := t.unheld[key]; !ok {
		t.unheld[key] = v
	}
}

// defaulted reads an assigning expansion's default given to a list: to a code
// list with a plain key and a default the walk reads, it is that entry's
// value; otherwise a change step 22 does not read, and for a code list a
// value the walk does not hold.
func (t *unreadTables) defaulted(table, key string, indexed bool, value string, readable bool) {
	if !commandTable(table) {
		return
	}
	shown := "${" + table + "[" + key + "]:=…}"
	if codeTable(table) && indexed && plainKey(key) && readable {
		t.subst[table]++
		t.defaults = append(t.defaults, value)
		return
	}
	t.unread(tableChange{verb: shown, table: table, key: key, every: !indexed || !plainKey(key), run: t.at,
		expansion: true})
	if codeTable(table) {
		v := unheldValue{verb: shown, entry: table + "[" + key + "]"}
		if indexed && plainKey(key) {
			t.unheld[key] = v
		} else if t.every == nil {
			t.every = &v
		}
	}
}

// defaultOf is an assigning expansion's default, up to its `}`, and whether
// the walk can read it: one holding a `$`, a backtick or a nested `${` it
// cannot.
func defaultOf(rest string) (string, bool) {
	v, _, closed := strings.Cut(rest, "}")
	if !closed {
		return "", false
	}
	return v, !strings.ContainsAny(v, "$`")
}

// callback reads emulate's -c and mapfile's or readarray's -C, whose string
// the shell runs: one not written out whole is text the hook does not read.
func (t *unreadTables) callback(words, marks []string) {
	program := base(words[0])
	letter := "c"
	why := "`emulate -c` runs a string the shell builds when the line runs"
	route := "write the string out in single quotes, with none of `$`, a backtick, `%`, `(`, `)`, `{`, `}`, " +
		"`*`, `?`, `[`, `~` or `!`, and no leading `=`, or run the commands without `emulate -c`"
	if program != "emulate" {
		letter = "C"
		why = "`" + program + " -C` runs a callback the shell builds when the line runs"
		route = "write the callback out in single quotes, with none of `$`, a backtick, `%`, `(`, `)`, `{`, `}`, " +
			"`*`, `?`, `[`, `~` or `!`, and no leading `=`, or read the lines in a `while read` loop"
	}
	change := tableChange{family: familySecond, every: true, run: t.at, why: why, route: route,
		callback: program != "emulate"}
	for i := 1; i < len(words); i++ {
		w := words[i]
		if !strings.HasPrefix(w, "-") || strings.HasPrefix(w, "--") || !strings.Contains(w[1:], letter) {
			continue
		}
		at := i + 1
		if rest := w[strings.Index(w, letter)+1:]; rest != "" {
			if !writtenOut(rest) {
				t.unread(change)
			}
			continue
		}
		if at < len(marks) && !writtenOut(marks[at]) {
			t.unread(change)
		}
	}
}

// printPrompt reads `print -P`: text not written out, with prompt escapes
// allowed, may change what a name runs under prompt_subst.
func (t *unreadTables) printPrompt(words, marks []string) {
	prompt := false
	i := 1
	for ; i < len(words) && strings.HasPrefix(words[i], "-") && words[i] != "-" && words[i] != "--"; i++ {
		prompt = prompt || strings.Contains(words[i], "P")
	}
	if !prompt {
		return
	}
	for ; i < len(marks); i++ {
		m := strings.NewReplacer("%", "", "{", "", "}", "", "(", "", ")", "").Replace(marks[i])
		if !writtenOut(m) {
			t.second("`print -P` expands prompt text the shell builds when the line runs, under `prompt_subst`",
				"write the text out in single quotes, "+
					"without `$` or backticks, or use `print` without `-P`")
			return
		}
	}
}

// second notes text the shell expands a second time, which may change what
// any name runs.
func (t *unreadTables) second(why, route string) {
	t.unread(tableChange{family: familySecond, every: true, run: t.at, why: why, route: route})
}

const (
	expandAgainRoute = "write the expansion out, without `PS4` or the `(e)` flag; to trace a line, use `set -x` " +
		"with the default `PS4`, or run the trace in a call of its own"
	zstyleRoute = "store the value with `zstyle` without `-e`, or run the code directly"
)

// verdict is step 22's refusal for Inspect: where the line changes a list in
// a way the walk does not splice in, or names one, every other command on it
// is unreadable to the git rules, wherever it stands. The first such command
// is named.
func (t *unreadTables) verdict(text string, runs []ran) (Finding, bool) {
	changes := t.changes
	if t.expandsAgain != nil {
		changes = append(changes, *t.expandsAgain)
	}
	t.programWordMentions(text, runs)
	for _, name := range append([]string{"BASH_CMDS", "BASH_ALIASES"}, zshTables...) {
		if t.named[name] > t.subst[name]+t.written(name) {
			changes = append(changes, tableChange{table: name, family: familyName, every: true, run: -1})
		}
	}
	if len(changes) == 0 {
		return Finding{}, false
	}
	other, ok := t.otherCommand(text, runs, changes)
	if !ok {
		return Finding{}, false
	}
	return changeFinding(changes[0], other), true
}

// programWordMentions counts the mentions a run's program word makes that
// are no unread change. Read as some shells read it, a plain entry is the
// program word: it is the same entry, spliced in all the same. And a run of a
// program by the table's name changes no table: a nameref's target, asked as
// a command, is `BASH_CMDS` alone, and `functions[` or `BASH_CMDS[s]` alone
// is a fragment, or a nameref's target. `commands[(e)g]=…` is lexed with
// `commands[` as its program word too, and is a change.
func (t *unreadTables) programWordMentions(text string, runs []ran) {
	for _, r := range runs {
		if len(r.words) == 0 || r.extra {
			continue
		}
		w := r.words[0]
		if a, ok := readAssignment(w); ok && commandTable(a.name) && a.indexed && !a.appends && plainKey(a.subscript) {
			t.subst[a.name]++
		}
		if name, _, _ := strings.Cut(w, "["); commandTable(name) && (w == name || strings.TrimSpace(text) == w) {
			t.subst[name]++
		}
	}
}

// written counts the changes a run made to the list name, each of which
// names it once.
func (t *unreadTables) written(name string) int {
	n := 0
	for _, c := range t.changes {
		if c.table == name && c.run >= 0 {
			n++
		}
	}
	return n
}

// otherCommand is the program word of the first run on the line that is not
// one of the changes' own, nor excepted: an assignment alone, a setting
// builtin's run that makes the change, a run whose own words make the
// change, or, where every change is bash's, `:` and `shopt`. The last three
// trust the program word, which a change on the line could rename, so they
// hold only where no change could rename an excepted run (security F-24), or
// where the change ends the line (F-32).
func (t *unreadTables) otherCommand(text string, runs []ran, changes []tableChange) (string, bool) {
	x := exceptionsOf(changes)
	body := literalBodies(runs)
	if i := callbackRun(t.line, runs, changes); i >= 0 {
		body[i] = true
	}
	orderFree := t.orderFree(text, changes, x.names(runs))
	for i, r := range runs {
		words, _ := linedUp(r.words, r.marked)
		// A value is read where it is written, and judged there; the command
		// that gives it is a run of its own, and named if it is not excepted.
		if r.extra || r.value || body[i] || len(words) == 0 || notACommand(words[0]) {
			continue
		}
		if orderFree && x.excepted(i, r, words) {
			continue
		}
		return words[0], true
	}
	return "", false
}

// exceptions are what excepts a run by its program word: the runs that made
// a change, other than by an assigning expansion, and, where every change is
// bash's, `:` and `shopt`.
type exceptions struct {
	own      map[int]bool
	bashOnly bool
}

func exceptionsOf(changes []tableChange) exceptions {
	x := exceptions{own: map[int]bool{}, bashOnly: true}
	for _, c := range changes {
		if c.run >= 0 && !c.expansion {
			x.own[c.run] = true
		}
		x.bashOnly = x.bashOnly && (c.table == "BASH_CMDS" || c.table == "BASH_ALIASES")
	}
	return x
}

// excepted reports whether the i-th run is excepted, by its own change, as
// `:` or `shopt`, or by exception 3.
func (x exceptions) excepted(i int, r ran, words []string) bool {
	return x.own[i] || x.bashOnly && (words[0] == ":" || words[0] == "shopt" && shoptOperands(words[1:])) ||
		ownExpansion(r, words)
}

// names are the program words of the excepted runs, which a change must not
// rename for the exceptions to hold.
func (x exceptions) names(runs []ran) []string {
	var out []string
	for i, r := range runs {
		words, _ := linedUp(r.words, r.marked)
		if !r.extra && len(words) > 0 && !notACommand(words[0]) && x.excepted(i, r, words) {
			out = append(out, words[0])
		}
	}
	return out
}

// literalBodies are the runs the lexer made of an array literal's elements,
// which it reads as a subshell: in `declare -a commands=(x)` the `x` is a
// value, not a run (exception 2). A substitution in an element is a run, and
// is not among them.
func literalBodies(runs []ran) map[int]bool {
	body := map[int]bool{}
	for i, r := range runs {
		if r.literal == "" {
			continue
		}
		elements := literalElements(r.literal)
		for j := i + 1; j < len(runs) && !runs[j].extra && len(runs[j].words) > 0; j++ {
			if runs[j].value {
				continue
			}
			// The body is in a group of its own; a run after the literal is not.
			if runs[j].group == r.group || slices.ContainsFunc(runs[j].words, func(w string) bool { return !elements[w] }) {
				break
			}
			body[j] = true
		}
	}
	return body
}

// literalElements are the words a list literal's elements lex to, each
// element's own words and not those of a substitution in it.
func literalElements(literal string) map[string]bool {
	elements := map[string]bool{}
	for _, e := range literalWords(literal) {
		commands := lex(e, false).commands
		if len(commands) == 0 {
			continue
		}
		for _, w := range commands[len(commands)-1] {
			elements[w] = true
		}
	}
	return elements
}

// callbackRun is the index of the one run D-28 excepts, or -1: a mapfile or
// readarray run whose own `-C` operand makes the line's only unread change,
// its program word written out and not renamed, that ends the line. Its
// callback is built after the builtin was looked up, so it cannot rename that
// run, and nothing after it is left to use the change; the golden's fragments
// `mapfile -tC '` and its kin keep the base's answer. Any other run, a
// callback's or a trap's included, is still another command.
func callbackRun(line string, runs []ran, changes []tableChange) int {
	if len(changes) != 1 || !changes[0].callback || changes[0].run < 0 || changes[0].run >= len(runs) {
		return -1
	}
	r := runs[changes[0].run]
	words, marks := linedUp(r.words, r.marked)
	if len(words) == 0 || words[0] != marks[0] || words[0] != "mapfile" && words[0] != "readarray" ||
		r.renamedFrom != "" || len(r.wrappers) > 0 || !endsLineWith(line, words) {
		return -1
	}
	// A name step 22 splices in, an alias, a hash or a plain table entry,
	// is not the builtin written.
	names := map[string]renamed{}
	for _, other := range runs {
		w, _ := linedUp(other.words, other.marked)
		renames(other, w, names)
	}
	if _, ok := names[words[0]]; ok {
		return -1
	}
	return changes[0].run
}

// endsLineWith reports whether the last command of text, read outside
// quotes, substitutions and expansions, is words: only blanks and one `;` may
// follow it (F-32's structural test). A newline, `&`, `|`, a closer or a
// comment after the command's start ends that test with no match, and a text
// that ends inside a quote still in the command passes.
func endsLineWith(text string, words []string) bool {
	rs := []rune(strings.TrimRight(text, " \t"))
	if n := len(rs); n > 0 && rs[n-1] == ';' {
		rs = []rune(strings.TrimRight(string(rs[:n-1]), " \t"))
	}
	start := 0
	for j := 0; j < len(rs); j++ {
		switch r := rs[j]; {
		case r == '\\':
			j++
		case r == '\'' || r == '"' || r == '`':
			j = find(rs, j+1, r)
		case r == '$' && j+1 < len(rs) && (rs[j+1] == '(' || rs[j+1] == '{'):
			j = matching(rs, j+1)
		case strings.ContainsRune(";&|\n(){}#", r):
			start = j + 1
		}
	}
	rest := strings.TrimLeft(string(rs[min(start, len(rs)):]), " \t")
	commands := lex(rest, false).commands
	return len(commands) > 0 && slices.Equal(commands[len(commands)-1], words)
}

// notACommand reports a program word written as an assignment, or as an
// element of a list literal, which some shells read as the program.
func notACommand(word string) bool {
	return assignmentShaped(word) || strings.HasPrefix(word, "[") && strings.Contains(word, "]=")
}

// shoptOperands reports words that are options and option names alone.
func shoptOperands(words []string) bool {
	for _, w := range words {
		if !strings.HasPrefix(w, "-") && strings.Trim(w, "abcdefghijklmnopqrstuvwxyz_") != "" {
			return false
		}
	}
	return true
}

// ownExpansion reports a run whose own words hold an assigning `${…}` of a
// list, whose program is `:` or whose every such key is plain and not the
// run's own program word: the shell expands a command's words before it looks
// the command up, so only that one name could be renamed by its own words.
func ownExpansion(r ran, words []string) bool {
	_, marks := linedUp(r.words, r.marked)
	found := false
	for _, m := range marks {
		for _, key := range assignedTableKeys(m) {
			found = true
			if words[0] != ":" && (!plainKey(key) || key == words[0]) {
				return false
			}
		}
	}
	return found
}

// assignedTableKeys are the keys of each assigning `${…}` of a command table
// in a marked word, in order.
func assignedTableKeys(m string) []string {
	var keys []string
	for i := strings.Index(m, "${"); i >= 0; {
		name, rest, _ := expansionHead(m[i+2:])
		if n, sub, _ := strings.Cut(name, "["); assigningOperator(rest) != "" && commandTable(n) {
			keys = append(keys, strings.TrimSuffix(sub, "]"))
		}
		next := strings.Index(m[i+2:], "${")
		if next < 0 {
			break
		}
		i += 2 + next
	}
	return keys
}

// orderFree reports whether no change on the line could rename an excepted
// run: each writes a path list, or a code list with a plain key that no
// excepted run has as its program word and with no change to every name,
// and a BASH_ALIASES change has no newline after it, as an alias reaches the
// lines after it. A line whose change to BASH_ALIASES ends it, with nothing
// but blanks and one `;` after, is waived (F-32).
func (t *unreadTables) orderFree(text string, changes []tableChange, excepted []string) bool {
	free := true
	for _, c := range changes {
		switch {
		case c.table == "commands" || c.table == "BASH_CMDS":
		case c.every || c.family == familyName || c.family == familyFunc || c.family == familySecond:
			free = false
		case slices.Contains(excepted, c.key):
			free = false
		case c.table == "BASH_ALIASES" && strings.Contains(text[strings.LastIndex(text, c.table):], "\n"):
			free = false
		}
	}
	return free || endsWithAliasChange(text, changes)
}

// endsWithAliasChange reports a line whose changes are all to BASH_ALIASES,
// the last of which ends it: an assignment to an entry with nothing after it
// but blanks and one `;`. No loop, function, group, substitution or later run
// can follow it, and text before it was read before the alias existed.
func endsWithAliasChange(text string, changes []tableChange) bool {
	for _, c := range changes {
		if c.table != "BASH_ALIASES" {
			return false
		}
	}
	end := strings.TrimRight(text, " \t")
	end = strings.TrimSuffix(end, ";")
	end = strings.TrimRight(end, " \t")
	last := end[strings.LastIndexAny(end, " \t\n;&|")+1:]
	a, ok := readAssignment(last)
	return ok && a.indexed && !strings.ContainsAny(last, "`$(){}")
}

// changeFinding is step 22's refusal of a line whose change c leaves the hook
// unable to tell what other runs.
func changeFinding(c tableChange, other string) Finding {
	runs := ", so it cannot tell what " + shown(other) + " runs"
	verb := "this line"
	if c.verb != "" {
		verb = shown(c.verb)
	}
	f := Finding{Rule: "git-command-cannot-be-read"}
	switch {
	case c.family == familySecond:
		f.Reason, f.Route = c.why+", which can change what a name runs, and the hook does not read it"+runs, c.route
	case c.family == familyFunc:
		f.Reason = shown(c.table) + " hands a function to the bash it runs, and the hook does not read functions " +
			"given that way"
		f.Route = "define the function in the script itself, or write the program out"
	case c.family == familyName:
		f.Reason = "this line names " + shown(c.table) + ", a table of command names, in a way the hook does not " +
			"read as a change" + runs
		f.Route = "if the name is only text, put it in a file and pass the file, such as `git commit -F msg.txt`, " +
			"or run the other command in a call of its own"
	case c.family == familyKey:
		f.Reason = shown(c.verb) + " writes the table with a key written as " + shown(c.key) + ", and the hook " +
			"reads only an entry with a plain key and `=`" + runs
		f.Route = "write the entry with a plain key and `=`, such as `" + c.table + "[g]=PATH`, or use a plain " +
			"`alias NAME=VALUE`, which the hook reads"
	case c.table == "BASH_CMDS" || c.table == "BASH_ALIASES":
		f.Reason = verb + " changes " + shown(c.table) + ", which gives a program another name, and the hook does " +
			"not read names given that way" + runs
		f.Route = "give the name with a plain `alias NAME=VALUE`, which the hook reads, or write the program out"
	case slices.Contains(zshTables, c.table):
		f.Reason = verb + " names " + shown(c.table) + ", which in zsh is the table of command names, and the hook " +
			"cannot tell which shell runs this line" + runs
		f.Route = "use another variable name, such as `cmds`"
	default:
		f.Reason = verb + " sets " + shown(c.table) + ", a name the shell makes, which may be a table of command " +
			"names, and the hook does not read it" + runs
		f.Route = "write the variable's name out"
	}
	return f
}

// unheldFinding refuses a run of a name a code list was given a value the
// walk does not hold, whatever the run's words, and every run but the
// change's own where the key is made (security F-29, F-34).
func (t *unreadTables) unheldFinding(runs []ran) (Finding, bool) {
	if len(t.unheld) == 0 && t.every == nil {
		return Finding{}, false
	}
	own := map[int]bool{}
	for _, c := range t.changes {
		if c.run >= 0 {
			own[c.run] = true
		}
	}
	route := "write the function or alias out in full, such as `s() { … }` or `alias s='…'`, or give the entry " +
		"a written-out value, which the hook reads"
	for i, r := range runs {
		words, _ := linedUp(r.words, r.marked)
		if r.extra || len(words) == 0 || own[i] || notACommand(words[0]) {
			continue
		}
		name := shown(words[0])
		if v, ok := t.unheld[words[0]]; ok {
			return Finding{
				Rule: assignmentRule,
				Reason: shown(v.verb) + " gives " + shown(v.entry) + " a value the hook cannot read, and " + name +
					" runs it, so the hook cannot tell whether " + name + " is a person's command",
				Route: route,
			}, true
		}
		if v := t.every; v != nil {
			table, _, _ := strings.Cut(v.entry, "[")
			return Finding{
				Rule: assignmentRule,
				Reason: shown(v.verb) + " gives " + shown(v.entry) + " a value the hook cannot read, whatever its " +
					"name, and " + name + " runs it, so the hook cannot tell whether " + name + " is a person's command",
				Route: route + "; write the key out too, as `" + table + "[" + words[0] + "]` and not `" + v.entry + "`",
			}, true
		}
	}
	return Finding{}, false
}
