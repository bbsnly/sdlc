package shellpolicy

import (
	"slices"
	"strconv"
	"strings"
)

// The two checks here refuse by class, after every older rule. Rounds of
// review each found one more way a shell gives a name a new meaning, or ends a
// quote where the readings do not, and a list of spellings was always one
// short: so a line that changes what a name runs refuses a later review or
// person's command, and a line whose quoting no reading follows refuses where
// sdlc or git is on it. Neither keeps package state.

// commandTable reports whether name is a list that maps a name to what runs:
// zsh's from its parameter module and bash's two.
func commandTable(name string) bool {
	switch name {
	case "commands", "functions", "dis_functions", "functions_source", "dis_functions_source",
		"aliases", "dis_aliases", "galiases", "dis_galiases", "saliases", "dis_saliases",
		"BASH_CMDS", "BASH_ALIASES":
		return true
	}
	return false
}

// codeTable reports whether name is a list whose values are code: every one
// commandTable names but the two whose values are paths.
func codeTable(name string) bool {
	return commandTable(name) && name != "commands" && name != "BASH_CMDS" &&
		name != "functions_source" && name != "dis_functions_source"
}

// anyWordTable reports whether a list's names expand outside the first word,
// so that a write to it can rename a word anywhere on a later line.
func anyWordTable(name string) bool {
	switch name {
	case "galiases", "dis_galiases", "saliases", "dis_saliases":
		return true
	}
	return false
}

// declareFamily is the builtins whose operands are assignments or names.
func declareFamily(program string) bool {
	switch program {
	case "declare", "typeset", "local", "readonly", "export", "integer", "float", "private":
		return true
	}
	return false
}

// changeWalk is one reading of a line walked in order: what the changes so far
// gave a new meaning to.
type changeWalk struct {
	powerShell bool
	change     string          // the first change, as written, for the reason
	trap       bool            // the first change is a trap
	names      map[string]bool // the names the changes write out
	every      bool            // a change reads as every name
	aliases    map[string]string
	nameref    bool
	values     []string
	// t is what step 22 reads of the same walk: the changes it does not
	// substitute, and the values the walk does not hold.
	t unreadTables
}

// tableChanged refuses a later review or person's command on a line that
// changes what a name runs, on any of the line's readings. ask reads a
// value as a command under the entry point the line came in by, and read
// makes the line's readings, once for every rule that walks them. inspect is
// set for Inspect, whose git rules a qualifier that runs code makes unreadable;
// HumanDecisions reads only a person's commands.
func tableChanged(inspect bool, command string, powerShell bool, reading assignments, read func(string, bool) []pair,
	ask func(string) (Finding, bool)) (Finding, bool) {
	readings := read(command, powerShell)
	runsOf := make([][]ran, len(readings))
	flags := make([]flagLists, len(readings))
	// A trigger in any reading turns the group reading on for every one:
	// `eval "setopt globsubst"` ran a qualifier written in the outer text.
	subst := false
	for i, p := range readings {
		runsOf[i] = withAliasLines(p.text, powerShell, reading)
		if !powerShell {
			flags[i] = scanFlags(p.text)
			subst = subst || globSubstituted(p.text, flags[i].closers, runsOf[i])
		}
	}
	for i, p := range readings {
		// The whole command goes with the outer reading only: it holds the
		// here-document bodies that reading's text leaves out.
		line := ""
		if i == 0 {
			line = command
		}
		if f, ok := changedOn(inspect, subst, line, p.text, runsOf[i], flags[i], powerShell, reading, ask); ok {
			return f, true
		}
	}
	return Finding{}, false
}

func changedOn(inspect, subst bool, line, text string, runs []ran, flags flagLists, powerShell bool, reading assignments,
	ask func(string) (Finding, bool)) (Finding, bool) {
	w := changeWalk{powerShell: powerShell, names: map[string]bool{}, aliases: map[string]string{},
		t: unreadTables{line: line, subst: map[string]int{}, unheld: map[string]unheldValue{}}}
	if !powerShell {
		w.t.scanText(text, flags)
	}
	if f, ok := w.walk(runs, reading); ok {
		return f, true
	}
	if f, ok := w.askAll(ask); ok {
		return f, true
	}
	if f, ok := w.orderFree(runs); ok {
		return f, true
	}
	if inspect && !powerShell {
		if f, ok := w.t.verdict(text, runs); ok {
			return f, true
		}
	}
	if f, ok := w.t.unheldFinding(runs); ok {
		return f, true
	}
	if !powerShell && qualifierRuns(text, subst) {
		return qualifierFinding(inspect, runs)
	}
	return Finding{}, false
}

// walk reads the runs in order: each against the changes before it, then for
// the change it makes.
func (w *changeWalk) walk(runs []ran, reading assignments) (Finding, bool) {
	for i, r := range runs {
		// A value a change runs, and a script read again on its marks, are
		// read where they stand by every rule; they are no later run.
		if r.extra || r.value {
			continue
		}
		if w.changed() {
			if f, ok := w.later(r); ok {
				return f, true
			}
		}
		w.t.at = i
		if f, ok := w.record(r, reading); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// askAll asks the rules of each value a nameref may have written, and of
// each default an assigning expansion gives a code list's entry.
func (w *changeWalk) askAll(ask func(string) (Finding, bool)) (Finding, bool) {
	if f, ok := w.askValues(ask); ok {
		return f, true
	}
	for _, v := range w.t.defaults {
		if f, ok := ask(v); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// orderFree reads every run the walk kept with the line's final changes,
// since a use written before a change runs the new meaning in a function
// called after it, a loop's next pass or a trap (red-team F-17). sdlc
// written out keeps the reading it has where it stands.
func (w *changeWalk) orderFree(runs []ran) (Finding, bool) {
	if !w.changed() {
		return Finding{}, false
	}
	for _, r := range runs {
		words, _ := linedUp(r.words, r.marked)
		if r.extra || len(words) == 0 || isSdlc(words[0]) {
			continue
		}
		if f, ok := w.later(r); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// withAliasLines are a line's runs with each git alias's command line walked
// after the line, so a change and its use inside one alias line are read
// together.
func withAliasLines(text string, powerShell bool, reading assignments) []ran {
	runs, t := programsAt(text, powerShell, reading)
	lines, _ := gitAliasLines(text, runs, t, powerShell)
	for _, line := range lines {
		more, _ := programsAt(line, false, reading)
		runs = append(runs, more...)
	}
	return runs
}

// askValues asks the rules of each value a nameref on the line may have
// written, where one did.
func (w *changeWalk) askValues(ask func(string) (Finding, bool)) (Finding, bool) {
	if !w.nameref {
		return Finding{}, false
	}
	for _, v := range w.values {
		if f, ok := ask(v); ok {
			return namerefFinding(v, f), true
		}
	}
	return Finding{}, false
}

func (w *changeWalk) changed() bool { return w.change != "" }

// note records a change that names names, or every name where every is set.
func (w *changeWalk) note(r ran, every bool, names ...string) {
	if w.change == "" {
		w.change = shortened(strings.Join(r.words, " "))
		if len(r.words) == 0 {
			w.change = shortened(strings.Join(r.sets, " "))
		}
		w.trap = len(r.words) > 0 && base(r.words[0]) == "trap"
	}
	w.every = w.every || every
	for _, n := range names {
		w.names[n] = true
	}
}

// record reads one run for a change to what a name runs.
func (w *changeWalk) record(r ran, reading assignments) (Finding, bool) {
	for _, set := range append(append([]string{}, r.env...), r.sets...) {
		if a, ok := readAssignment(set); ok {
			w.assigned(r, a)
		}
	}
	words, marks := linedUp(r.words, r.marked)
	for _, m := range slices.Concat(marks, r.env, r.sets) {
		if f, ok := w.expansions(r, m); ok {
			return f, true
		}
	}
	if len(words) == 0 {
		return Finding{}, false
	}
	if r.defines {
		names := words
		if words[0] == "function" {
			names = words[1:]
		}
		every := false
		for _, n := range names {
			every = every || actsOnAnyName(n)
		}
		w.note(r, every, names...)
		return Finding{}, false
	}
	w.byProgram(r, words, marks, reading)
	return Finding{}, false
}

// assigned reads one assignment a run makes: a write to a list, or a value
// that names one, which a nameref or a later made name writes through.
func (w *changeWalk) assigned(r ran, a assignment) {
	w.values = append(w.values, a.value)
	if commandTable(tableName(a.value)) {
		w.note(r, true)
	}
	w.tableWrite(r, a.name, a.subscript, a.indexed, a.value)
	w.t.assigned(r, a)
}

// actsOnAnyName reports whether a function of this name runs with words of
// commands it does not name: the handler bash and zsh call with a command they
// cannot find, and a zsh trap function.
func actsOnAnyName(function string) bool {
	return function == "command_not_found_handle" || function == "command_not_found_handler" ||
		strings.HasPrefix(function, "TRAP")
}

// tableName is a value read as a list's name: up to its first `[`, and
// without a trailing `+`.
func tableName(v string) string {
	v, _, _ = strings.Cut(v, "[")
	return strings.TrimSuffix(v, "+")
}

// tableWrite records a write to a list, if name is one: the key it writes,
// or every name where no key is written out or the key is made.
func (w *changeWalk) tableWrite(r ran, name, subscript string, indexed bool, value string) {
	if !commandTable(name) {
		return
	}
	key := strings.ReplaceAll(subscript, `\`, "")
	if !indexed || anyWordTable(name) || key == "" || strings.ContainsAny(key, "$`*?[") || actsOnAnyName(key) {
		w.note(r, true)
		return
	}
	w.note(r, false, key)
	if name == "aliases" || name == "BASH_ALIASES" {
		w.aliases[key] = value
	}
}

// byProgram reads the builtins that change what a name runs.
func (w *changeWalk) byProgram(r ran, words, marks []string, reading assignments) {
	switch program := base(words[0]); {
	case program == "alias":
		w.alias(r, words, marks)
	case program == "unalias":
		w.unalias(r, words, marks)
	case program == "hash":
		w.hash(r, words, marks)
	case program == "trap":
		if action := trapAction(words[1:]); action != "" && action != "-" {
			w.note(r, true)
		}
	case program == "enable", program == "disable", program == "unfunction", program == "unhash",
		program == "autoload", program == "functions", program == "zmodload":
		w.note(r, true)
	case program == "unset":
		w.unset(r, words, marks)
	case declareFamily(program):
		w.declared(r, words, reading)
	case program == "set":
		w.setA(r, words, marks)
	case program == "print", program == "printf":
		w.printV(r, program, words, marks)
	case program == "mapfile", program == "readarray":
		w.mapfile(r, program, words, marks)
	case program == "emulate":
		w.t.callback(words, marks)
	case program == "zstyle" && slices.Contains(words[1:], "-e"):
		w.t.second("`zstyle -e` stores code that a later `zstyle` lookup runs", zstyleRoute)
	}
	if valueWriters[base(words[0])] {
		for i := 1; i < len(words); i++ {
			if !strings.HasPrefix(words[i], "-") {
				w.t.operand(base(words[0]), marks[i])
			}
		}
	}
}

// printV reads print's and printf's `-v NAME`, a write to NAME, and print's
// `-P`.
func (w *changeWalk) printV(r ran, program string, words, marks []string) {
	for i := 1; i+1 < len(words); i++ {
		if words[i] == "-v" {
			name, rest, indexed := strings.Cut(words[i+1], "[")
			w.tableWrite(r, name, strings.TrimSuffix(rest, "]"), indexed, "")
			w.t.operand(program+" -v", marks[i+1])
		}
	}
	if program == "print" {
		w.t.printPrompt(words, marks)
	}
}

// mapfile reads mapfile's or readarray's list, a write to it whole, and its
// `-C` callback.
func (w *changeWalk) mapfile(r ran, program string, words, marks []string) {
	if commandTable(words[len(words)-1]) {
		w.note(r, true)
		w.t.unread(tableChange{verb: program, table: words[len(words)-1], every: true, run: w.t.at})
	}
	w.t.callback(words, marks)
}

// alias reads `alias name=value …`: each name, made or written, and every name
// for an alias that expands outside the first word.
func (w *changeWalk) alias(r ran, words, marks []string) {
	for i := 1; i < len(words); i++ {
		word := words[i]
		if strings.HasPrefix(word, "-") || strings.HasPrefix(word, "+") {
			if word != "--" && strings.ContainsAny(word[1:], "gs") {
				w.note(r, true)
			}
			continue
		}
		name, value, ok := strings.Cut(word, "=")
		if !ok {
			continue
		}
		if madeWord(marks[i], w.powerShell) && madeName(marks[i]) || r.substituted {
			w.note(r, true)
			continue
		}
		w.note(r, false, name)
		w.aliases[name] = value
	}
}

// madeName reports whether the name part of an operand's mark, before its =,
// is made.
func madeName(mark string) bool {
	name, _, _ := strings.Cut(mark, "=")
	return !writtenOut(name)
}

func (w *changeWalk) unalias(r ran, words, marks []string) {
	for i := 1; i < len(words); i++ {
		switch {
		case words[i] == "-a":
			w.note(r, true)
		case strings.HasPrefix(words[i], "-"):
		case !writtenOut(marks[i]):
			w.note(r, true)
		default:
			w.note(r, false, words[i])
		}
	}
}

// hash reads bash's `hash -p path name`, the path attached or not, and zsh's
// `hash name=path`.
func (w *changeWalk) hash(r ran, words, marks []string) {
	path := false
	for i := 1; i < len(words); i++ {
		word := words[i]
		if strings.HasPrefix(word, "-") && word != "--" {
			gives, next := hashPath(word)
			path = path || gives
			if next {
				i++
			}
			continue
		}
		name, _, assigns := strings.Cut(word, "=")
		if !assigns && !path {
			continue
		}
		if !writtenOut(marks[i]) && (!assigns || madeName(marks[i])) {
			w.note(r, true)
			continue
		}
		w.note(r, false, name)
	}
}

// hashPath reads an option cluster of hash: whether it gives a path with -p,
// and whether that path is the next word rather than attached.
func hashPath(option string) (gives, next bool) {
	at := strings.IndexByte(option, 'p')
	return at >= 0, at == len(option)-1
}

func (w *changeWalk) unset(r ran, words, marks []string) {
	function := false
	for i := 1; i < len(words); i++ {
		word := words[i]
		if strings.HasPrefix(word, "-") {
			function = function || strings.ContainsRune(word, 'f')
			continue
		}
		if function {
			w.note(r, !writtenOut(marks[i]), word)
			continue
		}
		name, rest, indexed := strings.Cut(word, "[")
		w.tableWrite(r, name, strings.TrimSuffix(rest, "]"), indexed, "")
	}
}

// declared reads the declare family's operands: a list declared whole, and
// on a line with a nameref every value it assigns is read as a command.
func (w *changeWalk) declared(r ran, words []string, reading assignments) {
	nameref := false
	for _, word := range words[1:] {
		if strings.HasPrefix(word, "-") {
			nameref = nameref || base(words[0]) != "export" && strings.ContainsRune(word[1:], 'n')
			w.nameref = w.nameref || nameref
			continue
		}
		if !reading.is(word) && commandTable(tableName(word)) {
			w.note(r, true)
		}
		w.t.declared(r, base(words[0]), word, nameref)
	}
}

// setA reads zsh's `set -A name …` and `set +A name …`, a list assigned whole.
// A name the shell makes may be any list, so it is a change to every name, as
// a made name is for the other writers: read as the name written,
// `set -A ${n} s 'sdlc approve'; s US-001` changed nothing.
func (w *changeWalk) setA(r ran, words, marks []string) {
	at, ok := setAOperands(words)
	if !ok {
		return
	}
	if commandTable(words[at]) || !writtenOut(marks[at]) {
		w.note(r, true)
		w.t.unread(tableChange{verb: "set -A", table: words[at], every: true, run: w.t.at})
	}
	w.values = append(w.values, words[at+1:]...)
}

// expansions reads the `${…}` in a word that assign: a write to a list, read
// as any write is, and one with zsh's flags or bash's `!` before the name,
// which is refused wherever it stands.
func (w *changeWalk) expansions(r ran, word string) (Finding, bool) {
	for i := strings.Index(word, "${"); i >= 0; {
		head := word[i+2:]
		name, rest, flagged := expansionHead(head)
		if op := assigningOperator(rest); op != "" {
			if flagged {
				return flaggedExpansion(), true
			}
			n, sub, indexed := strings.Cut(name, "[")
			key := strings.TrimSuffix(sub, "]")
			w.tableWrite(r, n, key, indexed, "")
			value, readable := defaultOf(rest[len(op):])
			w.t.defaulted(n, key, indexed, value, readable)
		}
		next := strings.Index(head, "${")
		if next < 0 {
			break
		}
		i += 2 + next
	}
	return Finding{}, false
}

// expansionHead reads the start of a `${…}`: whether flags, a modifier or `!`
// come before the name, the name with its subscript, and what follows.
func expansionHead(head string) (name, rest string, flagged bool) {
	for head != "" && strings.ContainsRune("(=~^#+!", rune(head[0])) {
		flagged = true
		if head[0] == '(' {
			end := strings.IndexByte(head, ')')
			if end < 0 {
				return "", "", true
			}
			head = head[end+1:]
			continue
		}
		head = head[1:]
	}
	j := 0
	for j < len(head) && nameRune(rune(head[j])) {
		j++
	}
	if j < len(head) && head[j] == '[' {
		if end, ok := subscriptEnd(head, j); ok {
			j = end + 1
		}
	}
	return head[:j], head[j:], flagged
}

// assigningOperator is the assignment operator rest starts with: `=`, `:=`
// or zsh's `::=`, or "".
func assigningOperator(rest string) string {
	for _, op := range []string{"::=", ":=", "="} {
		if strings.HasPrefix(rest, op) {
			return op
		}
	}
	return ""
}

// later reads a run after a change: one whose program word is sdlc, or a name
// a change gave a new meaning, or any once a change reads as every name, is
// read from every word on for a review or a person's command.
func (w *changeWalk) later(r ran) (Finding, bool) {
	words, _ := linedUp(r.words, r.marked)
	if len(words) == 0 {
		return Finding{}, false
	}
	program := words[0]
	if !w.every && !isSdlc(program) && !w.names[program] {
		return Finding{}, false
	}
	// A help request to sdlc written out, where no change named it.
	if program == "sdlc" && !w.every && !w.names["sdlc"] && asksForHelp(words[1:]) {
		return Finding{}, false
	}
	read := w.expanded(words)
	for j := range read {
		args := read[j:]
		if readReview(args, args, w.powerShell).addWord {
			return w.finding(words, args, true, j == 1), true
		}
		if personOnly(args) {
			return w.finding(words, args, false, j == 1), true
		}
	}
	return Finding{}, false
}

// expanded is words as bash expands them after a program word whose alias
// value ends in a blank: each next word that is an alias the line defined is
// replaced by its value while the value before it ends in a blank. The
// program word itself is not replaced: a value that holds a whole command is
// read where it is defined.
func (w *changeWalk) expanded(words []string) []string {
	out := []string{words[0]}
	value := w.aliases[words[0]]
	for i := 1; i < len(words); i++ {
		next, ok := w.aliases[words[i]]
		if !ok || !strings.HasSuffix(value, " ") && !strings.HasSuffix(value, "\t") {
			return append(out, words[i:]...)
		}
		out = append(out, strings.Fields(next)...)
		value = next
	}
	return out
}

// finding is the class's refusal of a later run, words, read from args.
// subcommand is whether args start right after the program word, the one
// place the words can be meant as sdlc's: `git tag release` read from
// `release` was never meant as `sdlc release`, and asking whether it was read
// as a false alarm.
func (w *changeWalk) finding(words, args []string, review, subcommand bool) Finding {
	line, read := shortened(strings.Join(words, " ")), shortened("sdlc "+strings.Join(args, " "))
	f := w.changeSaid(line, read, words[0], review)
	switch {
	case review:
		f.Rule = reviewerRuleName
	case subcommand:
		sub := shortened(strings.Join(args[:min(len(args), 2)], " "))
		f.Route += "; if you meant `sdlc " + sub + "`, it is a person's to run, and a session that meant it hands " +
			"the story over"
	}
	return f
}

// changeSaid is the reason and the route for line, read as read after the
// line's first change, program being line's program word and review whether
// it reads as a review of the agent's own. A trap's route is
// not an alias's: a trap set in a command of its own fires as that command
// ends, so "run the change in its own command" ran an EXIT trap's cleanup
// before the command it was for.
func (w *changeWalk) changeSaid(line, read, program string, review bool) Finding {
	f := Finding{Rule: assignmentRule}
	if w.trap {
		how := "this line sets a trap (`" + w.change + "`), whose action can read a later command's words " +
			"(`$BASH_COMMAND`), and the rules do not read what the trap does"
		f.Reason = how + ", so `" + line + "` after it is read as `" + read + "`, a command the trap could run"
		if review && program == "sdlc" {
			f.Reason = "Your review is yours to record, but " + how
		}
		f.Route = "drop the trap and do the cleanup after the command on the same line (`" + line +
			"; <cleanup>`), or run the command on a line of its own"
		return f
	}
	how := "this line changes what a name runs (`" + w.change + "`)"
	f.Reason = how + ", and after it `" + line + "` is read as `" + read + "`, because the rules cannot tell which " +
		"program `" + shortened(program) + "` is"
	if review && program == "sdlc" {
		f.Reason = "Your review is yours to record, but " + how + ", and the rules cannot tell whether `sdlc` " +
			"still means sdlc"
	}
	f.Route = "run the alias, `hash`, function or other change in its own command, then this command in the next " +
		"one, with any `sdlc` written out"
	return f
}

// namerefFinding is the refusal of a value on a line that declares a nameref.
func namerefFinding(value string, f Finding) Finding {
	return Finding{
		Rule: assignmentRule,
		Reason: "this line declares a nameref (`declare -n`), which can make any name on the line write to a list of " +
			"aliases or functions, so every value it assigns is read as a command, and " + strconv.Quote(shortened(value)) +
			" would be refused as a command (" + f.Rule + ")",
		Route: "write to the variable by its own name rather than through a nameref, or put the nameref and the value " +
			"in separate commands",
	}
}

func flaggedExpansion() Finding {
	return Finding{
		Rule: assignmentRule,
		Reason: "this line assigns through a `${…}` with flags or `!`, which can change which name it writes and what " +
			"it stores, so the rules cannot read it",
		Route: "assign in a command of its own, by the name itself: `x=y`, or `n[k]=v`; to keep `:=`'s meaning, test " +
			"first, `[ -n \"$x\" ] || x=y`, and apply a flag where the value is read, `echo ${(L)x}`",
	}
}

// unclosedLine refuses a line whose quoting the rules cannot follow, where
// sdlc or git is on it: every reading ends inside a quote, or the lexer of a
// reading recorded that it read the line otherwise than the shells. On such a
// line the word boundaries are what is wrong, so it is read as text, which
// takes no position on where a quote ends. It lexes only a line holding a
// character a misreading needs.
func unclosedLine(command string, powerShell bool, reading assignments, read func(string, bool) []pair) (Finding, bool) {
	if !mayMisread(command, powerShell) {
		return Finding{}, false
	}
	pairs := read(command, powerShell)
	open, misread := len(pairs) > 0, false
	texts := []string{command, dequoted(command)}
	for _, p := range pairs {
		_, t := programsAt(p.text, powerShell, reading)
		l := lexUnder(p.text, powerShell, reading)
		open = open && l.unclosed
		misread = misread || t.misread || l.misread
		texts = append(texts, p.text)
	}
	if !open && !misread {
		return Finding{}, false
	}
	for _, text := range texts {
		if strings.Contains(text, "sdlc") || strings.Contains(text, "git") {
			return unclosedFinding(), true
		}
	}
	if readsAsDecision(dequotedWords(dequoted(command))) {
		return unclosedFinding(), true
	}
	return Finding{}, false
}

// mayMisread reports whether a line holds a character a misreading needs.
func mayMisread(command string, powerShell bool) bool {
	return !powerShell && (strings.ContainsAny(command, "'\"`") || strings.Contains(command, "$(") ||
		strings.Contains(command, "${") || strings.Contains(command, "=("))
}

// readsAsDecision reports whether words, from any one of them on, read as a
// review or a command only a person runs.
func readsAsDecision(words []string) bool {
	for j := range words {
		if readReview(words[j:], words[j:], false).addWord || personOnly(words[j:]) {
			return true
		}
	}
	return false
}

// dequoted is a line with each dollar sign followed by an empty pair of
// quotes taken out, then each backslash and newline, then every quote and
// backslash: `s""dlc`, `g\it` and `"g"it` read as sdlc and git however the
// shells close the quotes.
func dequoted(line string) string {
	line = strings.NewReplacer(`$''`, "", `$""`, "").Replace(line)
	line = strings.ReplaceAll(line, "\\\n", "")
	return strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(line)
}

// dequotedWords splits de-quoted text at blanks and at the characters that
// end a word or a command, so a program word the shell makes, `$(printf
// sd)lc`, leaves the words after it to be read.
func dequotedWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || strings.ContainsRune(";&|()<>`", r)
	})
}

func unclosedFinding() Finding {
	return Finding{
		Rule: assignmentRule,
		Reason: "the quoting on this line ends where the hook's reading of it does not, so the rules cannot tell " +
			"which words run as commands, and sdlc or git is on it, or its words read as a review or a command only " +
			"a person runs",
		Route: "close each quote where you mean it to end, and keep a quote out of a `${…}` default (set it in a " +
			"variable first); or run the sdlc or git command in a command of its own",
	}
}

// renamed is what a name the line renamed runs: an alias's value or a hashed
// path, as words with their marks.
type renamed struct {
	words, marks []string
	blank        bool // an alias value ending in a blank, which expands the next word too
}

// renamedRuns are a line's later runs whose program word the line made an
// alias of, or gave a path, with the value or the path spliced in front of
// the use's words as bash and zsh run them, so a line meets the rule its
// command meets: read as written, `alias s=sdlc; s approve US-001` was `s`.
// The class (tableChanged) is the guarantee; the splice names the rule.
func renamedRuns(runs []ran) (out []ran, words int) {
	names := map[string]renamed{}
	for _, r := range runs {
		if r.extra || r.value {
			continue
		}
		written, marks := linedUp(r.words, r.marked)
		if len(written) > 0 {
			if spliced, ok := splice(written, marks, names); ok {
				out = append(out, ran{words: spliced.words, marked: spliced.marks, group: r.group, piped: r.piped,
					substituted: r.substituted, env: r.env, script: true, renamedFrom: strings.Join(written, " ")})
				// Each replacement counts, not each name: a 1,024-word alias
				// used 682 times was read whole each time, for 1.3 s.
				if words += len(spliced.words); words > maxNameWords {
					return out, words
				}
			}
		}
		renames(r, written, names)
	}
	for _, v := range names {
		words += len(v.words)
	}
	return out, words
}

// splice puts what the program word was renamed to in its place, looking the
// new first word up again while it names a rename this chain has not used,
// and expanding the next word while an alias value ends in a blank.
func splice(words, marks []string, names map[string]renamed) (renamed, bool) {
	used := map[string]bool{}
	out := renamed{words: words, marks: marks}
	for {
		v, ok := names[out.words[0]]
		if !ok || used[out.words[0]] || len(v.words) == 0 {
			break
		}
		used[out.words[0]] = true
		rest, restMarks := out.words[1:], out.marks[1:]
		if v.blank && len(rest) > 0 {
			if next, ok := names[rest[0]]; ok {
				rest = slices.Concat(next.words, rest[1:])
				restMarks = slices.Concat(next.marks, restMarks[1:])
			}
		}
		out = renamed{words: slices.Concat(v.words, rest), marks: slices.Concat(v.marks, restMarks)}
	}
	return out, len(used) > 0
}

// renames records what a run renames: `alias name=value`, bash's `hash -p
// path name`, zsh's `hash name=path`, and a write with a written key to
// aliases, BASH_ALIASES, commands or BASH_CMDS.
func renames(r ran, words []string, names map[string]renamed) {
	// Under the declare family an entry is not spliced: step 22 refuses it
	// as a change it does not read.
	if len(words) > 0 && declareFamily(base(words[0])) {
		return
	}
	// Only a line of assignments alone splices what it sets: what `read` or
	// `printf -v` sets is an operand step 22 refuses, and `read` gives `$?`.
	sets := r.sets
	if len(words) > 0 {
		sets = nil
	}
	for _, set := range slices.Concat(r.env, sets) {
		setRenames(r, set, names)
	}
	if len(words) == 0 {
		return
	}
	switch base(words[0]) {
	case "alias":
		aliasRenames(words, r.substituted, names)
	case "hash":
		hashRenames(words, r.substituted, names)
	}
}

// setRenames records what one assignment to a renaming list gives: a plain
// entry, or each entry of a list literal.
func setRenames(r ran, set string, names map[string]renamed) {
	a, ok := readAssignment(set)
	switch {
	case !ok || !renamingTable(a.name):
	case a.indexed && !a.appends && plainKey(a.subscript):
		names[a.subscript] = tableRenamedTo(a.name, a.value, r.substituted)
	case !a.indexed && a.value == "" && r.literal != "":
		// The list's forms, `NAME=([KEY]=VALUE …)` in bash and `NAME=(KEY
		// VALUE …)` in zsh, with `+=` too: `BASH_ALIASES+=([g]=git)`.
		literalRenames(a.name, r.literal, r.substituted, names)
	}
}

// aliasRenames records `alias NAME=VALUE …`.
func aliasRenames(words []string, cut bool, names map[string]renamed) {
	for _, w := range words[1:] {
		if name, value, ok := strings.Cut(w, "="); ok && !strings.HasPrefix(w, "-") {
			names[name] = renamedTo(value, cut)
		}
	}
}

// renamingTable reports whether a list's entries give a name what it runs,
// as words step 22 splices in: the alias lists, the path lists and zsh's
// functions.
func renamingTable(name string) bool {
	switch name {
	case "aliases", "galiases", "saliases", "BASH_ALIASES", "commands", "BASH_CMDS", "functions":
		return true
	}
	return false
}

// plainKey reports a key the shells read as written: letters, digits, `_`,
// `-` and `.`. A quoted key, a subscript flag or a key the shell makes is
// not the key the shell uses (arbiter F-5).
func plainKey(key string) bool {
	return key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.") == ""
}

// tableRenamedTo is the words an entry of the list table gives its key: a
// path is one word, however many blanks it holds.
func tableRenamedTo(table, value string, cut bool) renamed {
	if table == "commands" || table == "BASH_CMDS" {
		return pathRenamedTo(value, cut)
	}
	return renamedTo(value, cut)
}

// pathRenamedTo is a path as the one word it splices in: `hash -p '/opt/git
// tools/bin/git' g` runs that one file.
func pathRenamedTo(path string, cut bool) renamed {
	if path == "" && !cut {
		return renamed{}
	}
	mark := path
	if cut || strings.ContainsAny(path, "$`") {
		mark = cutMark + path
	}
	return renamed{words: []string{path}, marks: []string{mark}}
}

// literalRenames records each entry of an array literal assigned to table:
// bash's `[KEY]=VALUE` elements, or zsh's key and value pairs.
func literalRenames(table, literal string, cut bool, names map[string]renamed) {
	elements := slices.Concat(lex(literal, false).commands...)
	if len(elements) > 0 && strings.HasPrefix(elements[0], "[") {
		for _, e := range elements {
			if a, ok := readAssignment("x" + e); ok && a.indexed && plainKey(a.subscript) {
				names[a.subscript] = tableRenamedTo(table, a.value, cut)
			}
		}
		return
	}
	for i := 0; i+1 < len(elements); i += 2 {
		if plainKey(elements[i]) {
			names[elements[i]] = tableRenamedTo(table, elements[i+1], cut)
		}
	}
}

// hashRenames records bash's `hash -p path name` and zsh's `hash name=path`.
func hashRenames(words []string, cut bool, names map[string]renamed) {
	path := ""
	for i := 1; i < len(words); i++ {
		w := words[i]
		switch {
		case strings.HasPrefix(w, "-p") && len(w) > 2:
			path = w[2:]
		case w == "-p" && i+1 < len(words):
			i++
			path = words[i]
		case strings.Contains(w, "="):
			name, value, _ := strings.Cut(w, "=")
			names[name] = pathRenamedTo(value, cut)
		case path != "":
			names[w] = pathRenamedTo(path, cut)
		}
	}
}

// renamedTo is a value as the words it splices in. One the outer shell cut,
// or holding a made word, splices as a made program word, so what follows
// it is read as after any made program word.
func renamedTo(value string, cut bool) renamed {
	words := strings.Fields(value)
	if len(words) == 0 && cut {
		words = []string{""}
	}
	marks := slices.Clone(words)
	if len(marks) > 0 && (cut || strings.ContainsAny(value, "$`")) {
		marks[0] = cutMark + marks[0]
	}
	return renamed{words: words, marks: marks, blank: strings.HasSuffix(value, " ") || strings.HasSuffix(value, "\t")}
}

// checkRenamed asks the sdlc rules of each run a line's renames splice.
func checkRenamed(command string, s State, reading assignments) (Finding, bool) {
	for _, p := range s.seen.readingsOf(command, s.PowerShell, reading) {
		runs, _ := programsAt(p.text, s.PowerShell, reading)
		spliced, words := renamedRuns(runs)
		if words > maxNameWords {
			return tooManyNameWords(), true
		}
		for _, r := range spliced {
			if f, ok := checkSdlcCommands(r.words, r.marked, r.piped, r.substituted, s); ok {
				return renamedFinding(f, r), true
			}
			// Every other rule reads the run as it runs, so that another name
			// for git is git to the git rules: `alias g=git` and `hash -p
			// /usr/bin/git g` each made `g init proto` a repository of a
			// subagent's own.
			if f, ok := inspectOnce(writtenRun(r), s, reading); ok {
				return renamedFinding(f, r), true
			}
		}
	}
	return Finding{}, false
}

// maxNameWords is how many words the other names a line gives may splice in
// between them, past which the hook does not read the line (perf F-4). An
// honest name is a handful of words.
const maxNameWords = 4096

// tooManyNameWords is the refusal of a line whose other names splice in more
// than maxNameWords words.
func tooManyNameWords() Finding {
	return Finding{
		Rule: tooManyReadings("", false).Rule,
		Reason: "the other names for programs given on this line (aliases, hash entries, alias arrays) expand to more " +
			"than " + strconv.Itoa(maxNameWords) + " words, more than the hook reads",
		Route: "write the commands out in full, without the alias, hash or array entry, or split the line into " +
			"shorter ones",
	}
}

// writtenRun is a spliced run written out as a line the rules read again:
// each word quoted, but for one the shell has yet to make, which stays as
// its mark, and with the assignments it runs with in front.
func writtenRun(r ran) string {
	parts := make([]string, 0, len(r.env)+len(r.words))
	for _, e := range r.env {
		if name, value, ok := strings.Cut(e, "="); ok {
			parts = append(parts, name+"="+shellQuoted([]string{value}))
		}
	}
	words, marks := linedUp(r.words, r.marked)
	for i, w := range words {
		if unexpanded(marks[i]) {
			parts = append(parts, marks[i])
			continue
		}
		parts = append(parts, shellQuoted([]string{w}))
	}
	return strings.Join(parts, " ")
}

// renamedFinding says the run was read through a rename.
func renamedFinding(f Finding, r ran) Finding {
	f.Reason += "; `" + shortened(r.renamedFrom) + "` is `" + shortened(strings.Join(r.words, " ")) +
		"`, because a name in it is an alias, or a `hash` path, defined earlier on this line"
	return f
}

// qualifierRoute is what to do about a glob qualifier that runs code.
const qualifierRoute = "write the code out as its own command instead of in a glob qualifier's `e:…:` or `+name`, " +
	"or pick the files another way, such as with `find`"

// qualifierRuns reports a zsh glob qualifier on text that may run code, or,
// where the line turns glob substitution on, a quoted group that may hold
// one. zsh runs the code while it expands the word, so it can give any name
// any body: `: *(e:'functions[s]="sdlc approve US-127"':); s` passed the
// released hook.
func qualifierRuns(text string, subst bool) bool {
	q := zshQualified(text)
	if q.deep || slices.ContainsFunc(q.bodies, qualifierCode) {
		return true
	}
	return subst && quotedGroupRuns(text)
}

// qualifierFinding refuses a line whose qualifier may run code. For Inspect
// it is the git rules' refusal, naming the line's first run; for
// HumanDecisions it is the person check's, since that run may be a person's
// command. A line with no run is let through.
func qualifierFinding(inspect bool, runs []ran) (Finding, bool) {
	i := slices.IndexFunc(runs, func(r ran) bool { return !r.extra && !r.value && len(r.words) > 0 })
	if i < 0 {
		return Finding{}, false
	}
	name := shown(runs[i].words[0])
	if inspect {
		return Finding{
			Rule: "git-command-cannot-be-read",
			Reason: "a glob qualifier's `e:…:` runs code the hook does not read, and that code can change what a name " +
				"runs, so it cannot tell what " + name + " runs",
			Route: qualifierRoute,
		}, true
	}
	return Finding{
		Rule: assignmentRule,
		Reason: "a glob qualifier's `e:…:` in `*(e:'…':)` runs code the hook does not read, and that code can give " +
			name + " any body, so the hook cannot tell whether " + name + " is a person's command",
		Route: qualifierRoute,
	}, true
}

// globSubstituted reports a reading that may turn on zsh's glob substitution,
// under which a qualifier in text the shell makes runs: a `~` in an
// expansion's prefix, a mention of `options`, or a run that sets an option at
// all. zsh folds an option's name, so no name is read: `set -o glob_subst`,
// `options[globsubst]=on` and `unsetopt noglobsubst` each ran one.
func globSubstituted(text string, closers map[int]int, runs []ran) bool {
	return tildePrefix(text, closers) || optionsNamed(text) || slices.ContainsFunc(runs, setsAnOption) ||
		shellGivenOption(text)
}

// shellGivenOption reports a shell, by name or by path and after env, exec,
// command, builtin or nohup, that is given an option word. The walk reads
// the string such a shell is handed as runs of their own, and the shell is
// not among them, so `zsh -o globsubst -c '…'` was no run that set an option
// (security F-41).
func shellGivenOption(text string) bool {
	if !strings.Contains(text, "sh") {
		return false
	}
	for _, words := range lex(text, false).commands {
		if at := shellAt(words); at >= 0 && slices.ContainsFunc(words[at+1:], optionWord) {
			return true
		}
	}
	return false
}

// shellAt is where a command's words run zsh, sh, bash or ksh, past its
// assignments and env, exec, command, builtin or nohup with their options;
// -1 where they run something else.
func shellAt(words []string) int {
	i := skipAssignments(words, 0)
	for i < len(words) {
		switch base(words[i]) {
		case "zsh", "sh", "bash", "ksh":
			return i
		case "env", "exec", "command", "builtin", "nohup":
			i = pastWrapperOptions(words, i+1)
		default:
			return -1
		}
	}
	return -1
}

// skipAssignments is the first word from i that is not an assignment.
func skipAssignments(words []string, i int) int {
	for i < len(words) && assignmentShaped(words[i]) {
		i++
	}
	return i
}

// pastWrapperOptions is the first word from i that is neither a wrapper's
// option nor an assignment, the options of env and exec that take the next
// word skipped with it.
func pastWrapperOptions(words []string, i int) int {
	for i < len(words) && (strings.HasPrefix(words[i], "-") || assignmentShaped(words[i])) {
		if slices.Contains([]string{"-a", "-u", "-C", "-P", "-S"}, words[i]) {
			i++
		}
		i++
	}
	return i
}

// tildePrefix reports a `~` outside single quotes in an expansion's prefix:
// in the run of `^`, `=` and `~` after a `$`, or after a `${`, before or after
// a flag group. `: ${(L)^~x}` ran the qualifier held in x. A bare `=~` is
// bash's match, not an expansion. The flag group's closer is the one scanFlags
// found, in the same pass that reads the flags (perf F-12).
func tildePrefix(text string, closers map[int]int) bool {
	double := false
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\':
			i++
		case c == '"':
			double = !double
		case c == '\'' && !double:
			i = singleQuoteEnd(text, i)
		case c == '$' && i+1 < len(text) && tildeAfter(text, i, closers):
			return true
		}
	}
	return false
}

// tildeAfter reports a `~` in the prefix of the expansion whose `$` is at i,
// before its flag group or after it.
func tildeAfter(text string, i int, closers map[int]int) bool {
	j, braced := i+1, text[i+1] == '{'
	if braced {
		j++
	}
	j, tilde := prefixRun(text, j)
	if tilde {
		return true
	}
	// A list scanFlags did not reach stands after one that did not close,
	// which already counts as a second expansion.
	closeAt, ok := closers[j]
	if !braced || !ok || j >= len(text) || text[j] != '(' {
		return false
	}
	_, tilde = prefixRun(text, closeAt+1)
	return tilde
}

// prefixRun is the end of the run of `^`, `=` and `~` from j, and whether it
// holds a `~`.
func prefixRun(text string, j int) (int, bool) {
	tilde := false
	for ; j < len(text) && strings.IndexByte("^=~", text[j]) >= 0; j++ {
		tilde = tilde || text[j] == '~'
	}
	return j, tilde
}

// optionsNamed reports `options`, zsh's table of options, where the shell
// takes it as a parameter: `options[`, `$options`, `${options` or
// `${(flags)options`. A setting builtin's operand is read from the lexed
// words, by setsAnOption.
func optionsNamed(text string) bool {
	for i := 0; ; {
		k := strings.Index(text[i:], "options")
		if k < 0 {
			return false
		}
		at, end := i+k, i+k+len("options")
		if end < len(text) && text[end] == '[' ||
			at > 0 && (text[at-1] == '$' || text[at-1] == '{' && at > 1 && text[at-2] == '$' || text[at-1] == ')') {
			return true
		}
		i = end
	}
}

// setsAnOption reports a run that may set a shell option, read on its program
// word after the walk takes the wrappers off: `setopt`, `unsetopt`,
// `emulate`, `set` or a shell given an option word, or any run with
// `options` as a lexed word or the name of one, so that
// `read -r 'options[globsubst]' <<< on` counts.
func setsAnOption(r ran) bool {
	for _, w := range slices.Concat(r.words, r.sets, r.env) {
		if name, _, _ := strings.Cut(strings.TrimLeft(w, "-+"), "="); name == "options" || strings.HasPrefix(name, "options[") {
			return true
		}
	}
	if len(r.words) == 0 {
		return false
	}
	switch base(r.words[0]) {
	case "setopt", "unsetopt", "emulate":
		return true
	case "set", "zsh", "sh", "bash", "ksh":
		return slices.ContainsFunc(r.words[1:], optionWord)
	}
	return false
}

// optionWord reports a shell's option word: `-o`, `+o`, a `--` name, or a
// bundle that holds `o`. GLOB_SUBST has no letter of its own, so these are
// the ways to set it.
func optionWord(w string) bool {
	switch {
	case w == "-o" || w == "+o":
		return true
	case strings.HasPrefix(w, "--"):
		return len(w) > 2
	case len(w) > 2 && (w[0] == '-' || w[0] == '+'):
		return strings.IndexByte(w[1:], 'o') >= 0
	}
	return false
}

// quotedGroupRuns reports a parenthesised group in the line's quoted text,
// in quotes, in `$'…'` or after a backslash, that holds an `e`, a `+`, a `$`
// or a backtick before its `)`. Under glob substitution the shell may make a
// qualifier of it, and the quoting it will have then is not known, so no
// stop is read. Where each group ends, and where the next telling byte
// stands, are found once from the end.
func quotedGroupRuns(text string) bool {
	nextClose, nextCode := nextFrom(text, ")"), nextFrom(text, "e+$`")
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		group := false
		switch {
		case c == '\\' && quote != '\'':
			group = i+1 < len(text) && text[i+1] == '('
			i++
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote != 0 && c == quote:
			quote = 0
		case c == '(' && quote != 0:
			group = true
		}
		if group && nextCode[i] < nextClose[min(i+1, len(text))] {
			return true
		}
	}
	return false
}

// nextFrom is, for each offset of text and its end, where the next byte of
// set stands from there on, or the end: one pass from the end.
func nextFrom(text, set string) []int {
	next := make([]int, len(text)+1)
	next[len(text)] = len(text)
	for i := len(text) - 1; i >= 0; i-- {
		next[i] = next[i+1]
		if strings.IndexByte(set, text[i]) >= 0 {
			next[i] = i
		}
	}
	return next
}
