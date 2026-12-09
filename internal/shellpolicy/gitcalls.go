package shellpolicy

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bbsnly/sdlc/internal/pathrules"
)

// git runs more than its words show. An alias given with -c, set in git's
// configuration variables or in the environment the session started with,
// runs another subcommand, or a command line of its own; a subcommand the
// shell has yet to work out could be any of them; and GIT_DIR, GIT_WORK_TREE,
// GIT_INDEX_FILE and core.worktree point it at another checkout from anywhere
// earlier in the command. `git -c alias.gone='worktree remove --force' gone .`
// was a command called gone, and `export GIT_WORK_TREE=/elsewhere; git
// commit` a commit in this checkout. What follows reads a git command as git
// will run it, as far as the command says, and refuses one it cannot read.

// maxGitDepth is how deep aliases, and the command lines they hand the shell,
// are read, as programsWithin reads scripts.
const maxGitDepth = 4

// maxAliasText bounds the command lines `!` aliases hand the shell that one
// reading of a command reads, counted each time one runs. Each is read
// wherever it runs, so an alias that runs another k times, four deep, was read
// k to the fourth times: at 50 a level, 1.6 KB took 30 s, past what Claude
// Code gives the hook, and the command ran unchecked. Counted in lines, two
// levels of 4,000 still took 4.5 s: the time goes on the text. Going over is
// refused, as a glob that could reach too many places is.
const maxAliasText = 64 << 10

// environment is the variables each command of a line runs with, as far as the
// line and the environment the session started with say. Names are compared
// in upper case: Windows' are not case-sensitive, and nothing is lost by
// reading POSIX's the same way.
type environment struct {
	t *subshells
	// sets is what each subshell has set so far, by name.
	sets map[int]map[string]string
	// outer is where a name the line does not set is looked up. here is
	// whether the command line set it, rather than the session's environment.
	outer func(name string) (value string, here, ok bool)
	// handed is what a `!` alias's command line is handed by the git command
	// running it: its settings, which git passes on in GIT_CONFIG_PARAMETERS.
	handed []setting
	// found is what the subshells from a group up give a name, kept until the
	// line next sets or unsets anything. Each run asks for every git variable,
	// and climbing the whole chain each time made a line of 64 KiB of nested
	// groups take 22 s of the hook's 25 (code review, perf F-1).
	found map[int]map[string]climbed
}

// climbed is what the subshells from a group up give a name: a value, unset,
// or nothing, which leaves it to outer.
type climbed struct {
	value string
	state byte
}

// The states of a climbed name; the zero state is nothing.
const (
	climbedSet byte = iota + 1
	climbedUnset
)

// unset marks a variable `unset` took away.
const unset = "\x00"

// unknownValue is a value the command gives that the hook cannot work out,
// such as what read takes from standard input. Like a variable the shell has
// yet to expand, it names no place that can be found.
const unknownValue = "$?"

func newEnvironment(text string, s State, t *subshells) *environment {
	// PowerShell sets a variable with a statement the lexer does not read as an
	// assignment. Each is read from the whole command, and counts for every
	// command in it.
	global := map[string]string{}
	if s.PowerShell {
		for _, m := range powerShellSets.FindAllStringSubmatch(text, -1) {
			name := strings.ToUpper(m[1] + m[2] + m[3] + m[4])
			global[name] = strings.Trim(m[5], `'"`)
		}
	}
	carried := s.Carried
	return &environment{t: t, sets: map[int]map[string]string{}, outer: func(name string) (string, bool, bool) {
		if v, ok := global[name]; ok {
			return v, true, true
		}
		if carried != nil {
			if v := carried(name); v != "" {
				return v, false, true
			}
		}
		return "", false, false
	}}
}

// powerShellSets matches PowerShell's ways of setting a variable for the
// commands after it: `$env:NAME = value` and `${env:NAME} = value`, or `+=`,
// Set-Item, New-Item, Set-Content and Add-Content on the env: drive, with or
// without -Path and -Value, and .NET's
// `[Environment]::SetEnvironmentVariable('NAME', value)`, with or without a
// third argument. A quoted value is one word, and anything else runs to a
// space or the end of the statement. Add-Content and `+=` are read as setting
// what they add, which is what they do to a variable nothing set before them.
// The same cmdlets with their parameters in another order are read from their
// words (powerShellItemSets).
var powerShellSets = regexp.MustCompile(`(?i)(?:\$env:([a-z_][a-z0-9_]*)\s*\+?=\s*|` +
	`\$\{env:([a-z_][a-z0-9_]*)\}\s*\+?=\s*|` +
	`\b(?:set-item|new-item|set-content|add-content|si|ni|sc|ac)\s+` +
	`(?:-path\s+)?env:[\\/]?([a-z_][a-z0-9_]*)\s+(?:-value\s+)?|` +
	`setenvironmentvariable\(\s*['"]([a-z_][a-z0-9_]*)['"]\s*,\s*)` +
	`('[^']*'|"[^"]*"|[^\s;),|]+)`)

// within is the environment of a command line an alias hands the shell, which
// starts with what the git command handing it over runs with, and is handed
// that command's settings. Read without them, `git b` inside
// `git -c alias.a='!git b' -c alias.b='worktree prune' a` was a subcommand
// called b, and the prune met no rule.
func (e *environment) within(r ran, t *subshells, handed []setting) *environment {
	return &environment{t: t, sets: map[int]map[string]string{}, outer: func(name string) (string, bool, bool) {
		return e.get(r, name)
	}, handed: handed}
}

// record keeps what r sets, or unsets, for the commands after it in its
// subshell.
func (e *environment) record(r ran) {
	keep := func(name, value string) {
		e.found = nil
		m := e.sets[r.group]
		if m == nil {
			m = map[string]string{}
			e.sets[r.group] = m
		}
		m[strings.ToUpper(name)] = value
	}
	for _, a := range r.sets {
		keep(assignedSetting(a))
	}
	if len(r.words) > 1 && base(r.words[0]) == "unset" {
		for _, name := range r.words[1:] {
			if !strings.HasPrefix(name, "-") {
				keep(name, unset)
			}
		}
	}
}

// get is a variable as r runs with it, whether the command line set it, and
// whether it is set at all.
func (e *environment) get(r ran, name string) (value string, here, ok bool) {
	name = strings.ToUpper(name)
	if v, ok := assigned(r.env, name); ok {
		return v, true, true
	}
	switch l := e.climb(r.group, name); l.state {
	case climbedSet:
		return l.value, true, true
	case climbedUnset:
		return "", false, false
	}
	return e.outer(name)
}

// climb is what the subshells from group g up give name, the nearest first,
// read once for each group on the way until the line next changes a variable.
func (e *environment) climb(g int, name string) climbed {
	var path []int
	var l climbed
	for {
		if c, ok := e.found[g][name]; ok {
			l = c
			break
		}
		path = append(path, g)
		if c, ok := e.setIn(g, name); ok || g == 0 {
			l = c
			break
		}
		g = e.t.parent[g]
	}
	if e.found == nil {
		e.found = map[int]map[string]climbed{}
	}
	for _, p := range path {
		if e.found[p] == nil {
			e.found[p] = map[string]climbed{}
		}
		e.found[p][name] = l
	}
	return l
}

// setIn is what subshell g itself gives name, and whether it gives it
// anything: what the line set or unset there so far, or what g started with.
func (e *environment) setIn(g int, name string) (climbed, bool) {
	if v, ok := e.sets[g][name]; ok {
		if v == unset {
			return climbed{state: climbedUnset}, true
		}
		return climbed{value: v, state: climbedSet}, true
	}
	if v, ok := assigned(e.t.env[g], name); ok {
		return climbed{value: v, state: climbedSet}, true
	}
	return climbed{}, false
}

// assignedSetting is the name an assignment sets and the value it gives it. An
// append's value is the old one and more, and a subscripted write sets an
// element: neither is the value written, so neither is known.
func assignedSetting(assign string) (name, value string) {
	name, value, _ = strings.Cut(assign, "=")
	if read, ok := readAssignment(assign); ok {
		name, value = read.name, read.value
		if read.appends || read.indexed {
			value = unknownValue
		}
	}
	return name, value
}

// assigned is the last value assigns, NAME=value, gives name.
func assigned(assigns []string, name string) (string, bool) {
	for _, assign := range slices.Backward(assigns) {
		if n, v := assignedSetting(assign); strings.ToUpper(n) == name {
			return v, true
		}
	}
	return "", false
}

// setting is one of git's configuration settings a command runs with.
type setting struct {
	key, value string
	// here is whether the command line gives it, rather than the environment
	// the session started with, which a person set before it did.
	here bool
	// known is whether its value can be read: not where the shell has yet to
	// expand it, or --config-env names a variable nothing sets.
	known bool
}

// settings are what git's configuration variables give r, and the part of
// them that cannot be read, where the command line set one that way. The
// session's own are read for their aliases, and never refused: an agent
// cannot spell out what a person's environment set.
func (e *environment) settings(r ran) (out []setting, unread string) {
	if v, here, ok := e.get(r, "GIT_CONFIG_PARAMETERS"); ok {
		pairs, parsed := configParameters(v)
		switch {
		case here && (unexpanded(v) || !parsed):
			unread = "GIT_CONFIG_PARAMETERS, whose value the shell has yet to expand or git would not read"
		case parsed:
			for _, p := range pairs {
				p.here = here
				out = append(out, p)
			}
		}
	}
	count, countHere, ok := e.get(r, "GIT_CONFIG_COUNT")
	if !ok {
		return out, unread
	}
	n, err := strconv.Atoi(strings.TrimSpace(count))
	switch {
	case err == nil:
	case unexpanded(count):
		// Every key there is, read as git reads them: from 0 to the first
		// one missing.
		n = -1
	default:
		// git refuses a count that is not a number, and runs nothing.
		return out, unread
	}
	for i := 0; n < 0 || i < n; i++ {
		key, keyHere, ok := e.get(r, "GIT_CONFIG_KEY_"+strconv.Itoa(i))
		if !ok {
			break
		}
		value, valueHere, _ := e.get(r, "GIT_CONFIG_VALUE_"+strconv.Itoa(i))
		out = append(out, setting{key: key, value: value, here: countHere || keyHere || valueHere, known: !unexpanded(value)})
	}
	return out, unread
}

// configFiles is a settings file the command points git at, which the hook
// does not read, or "" where it points it at none. /dev/null hides nothing.
func configFiles(r ran, e *environment) string {
	for _, name := range []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG"} {
		v, here, ok := e.get(r, name)
		if !ok || !here {
			continue
		}
		switch strings.ToLower(clean(v)) {
		case "", "/dev/null", "nul":
			continue
		}
		return name + ", which points git at a settings file the hook does not read"
	}
	return ""
}

// configParameters reads GIT_CONFIG_PARAMETERS as git writes it: each setting
// quoted as the shell would quote it, `'key'='value'`, or `'key=value'` as git
// wrote it before 2.31, separated by spaces.
func configParameters(v string) ([]setting, bool) {
	var out []setting
	for i := 0; ; {
		for i < len(v) && strings.IndexByte(" \t\r\n", v[i]) >= 0 {
			i++
		}
		if i == len(v) {
			return out, true
		}
		key, n, ok := sqDequote(v[i:])
		if !ok {
			return nil, false
		}
		i += n
		var value string
		if i < len(v) && v[i] == '=' {
			if value, n, ok = sqDequote(v[i+1:]); !ok {
				return nil, false
			}
			i += 1 + n
		} else {
			key, value, _ = strings.Cut(key, "=")
		}
		out = append(out, setting{key: key, value: value, known: !unexpanded(value)})
	}
}

// sqDequote reads one string quoted as git's sq_quote quotes it from the front
// of s, where a quote or a ! inside closes the quotes, is escaped with a
// backslash and opens them again, and returns it and how much of s it took.
func sqDequote(s string) (string, int, bool) {
	if !strings.HasPrefix(s, "'") {
		return "", 0, false
	}
	var b strings.Builder
	for i := 1; ; {
		j := strings.IndexByte(s[i:], '\'')
		if j < 0 {
			return "", 0, false
		}
		b.WriteString(s[i : i+j])
		i += j + 1
		if i+2 < len(s) && s[i] == '\\' && s[i+2] == '\'' {
			b.WriteByte(s[i+1])
			i += 3
			continue
		}
		return b.String(), i, true
	}
}

// gitRead is a git command as git will run it.
type gitRead struct {
	// args are git's words after the program, with each alias it runs put in
	// place of its name.
	args []string
	sub  string
	at   int // where sub is in args, or len(args) where there is none
	// script is the command line a `!` alias hands the shell, with the words
	// after the alias's name.
	script string
	// settings are those git runs with: its configuration variables', then its
	// -c and --config-env, in the order it reads them.
	settings []setting
	// unread is the part that cannot be read, or "".
	unread  string
	aliased bool
}

// gitReadings are git's words read as git runs them, once for each word a
// brace list in the subcommand makes: `git {worktree,} prune` is `git worktree
// prune`, and bash drops the empty word. undecoded is a reading another
// decodes, which is left a subcommand the shell has yet to expand (see pair).
func gitReadings(args []string, env []setting, lookup func(string) (string, bool, bool), undecoded bool) []gitRead {
	_, at := gitOptions(args, env, lookup)
	if at == len(args) || !strings.Contains(args[at], "{") {
		return []gitRead{readGit(args, env, lookup, undecoded)}
	}
	words := braces(args[at])
	for _, w := range words {
		if open, _, _ := braceGroup(w); open >= 0 {
			return []gitRead{{args: args, at: at, sub: args[at],
				unread: "the subcommand " + shown(args[at]) + ", a brace list longer than the rules read"}}
		}
	}
	var out []gitRead
	for _, w := range words {
		variant := slices.Concat(args[:at], args[at+1:])
		if w != "" {
			variant = slices.Concat(args[:at], []string{w}, args[at+1:])
		}
		out = append(out, readGit(variant, env, lookup, undecoded))
	}
	return out
}

// readGit reads git's words, putting each alias git runs in place of its name
// until the subcommand is one of git's own.
func readGit(args []string, env []setting, lookup func(string) (string, bool, bool), undecoded bool) gitRead {
	g := gitRead{args: args}
	seen := map[string]bool{}
	for {
		g.settings, g.at = gitOptions(g.args, env, lookup)
		if g.at == len(g.args) {
			return g
		}
		g.sub = g.args[g.at]
		if unexpanded(g.sub) {
			if !undecoded {
				g.unread = "the subcommand " + shown(g.sub) + ", which the shell has yet to expand"
			}
			return g
		}
		name := strings.ToLower(g.sub)
		value, known, found := g.alias(name)
		switch {
		case !found:
			return g
		case seen[name]:
			g.unread = theAlias + shown(g.sub) + ", which leads back to itself"
			return g
		case !known:
			g.unread = theAlias + shown(g.sub) + ", whose value the shell has yet to expand"
			return g
		case len(seen) == maxGitDepth:
			g.unread = theAlias + shown(g.sub) + ", one of aliases nested deeper than the rules read"
			return g
		}
		seen[name] = true
		g.aliased = true
		if script, ok := strings.CutPrefix(value, "!"); ok {
			g.script = strings.TrimSpace(script + " " + shellQuoted(g.args[g.at+1:]))
			g.sub = ""
			return g
		}
		g.args = slices.Concat(g.args[:g.at], splitAlias(value), g.args[g.at+1:])
	}
}

// alias is the value git gives the alias name: the last one among the
// settings.
func (g gitRead) alias(name string) (value string, known, found bool) {
	for _, s := range slices.Backward(g.settings) {
		if k, ok := strings.CutPrefix(strings.ToLower(s.key), aliasPrefix); ok && k == name {
			return s.value, s.known, true
		}
	}
	return "", false, false
}

// gitOptions reads git's own options, in front of its subcommand: the settings
// they give it after env's, and where the subcommand is.
func gitOptions(args []string, env []setting, lookup func(string) (string, bool, bool)) ([]setting, int) {
	settings := append([]setting{}, env...)
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-c" && i+1 < len(args):
			i++
			key, value, _ := strings.Cut(args[i], "=")
			settings = append(settings, setting{key: key, value: value, here: true, known: !unexpanded(value)})
		case a == optConfigEnv && i+1 < len(args):
			i++
			settings = append(settings, configEnv(args[i], lookup))
		case strings.HasPrefix(a, "--config-env="):
			settings = append(settings, configEnv(strings.TrimPrefix(a, "--config-env="), lookup))
		case a == "-C" || a == optGitDir || a == optWorkTree || a == optNamespace || a == optAttrSource:
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return settings, i
		}
	}
	return settings, len(args)
}

// configEnv is the setting `--config-env=<name>=<variable>` gives git: the
// variable's value, which is unknown where nothing the hook can see sets it.
func configEnv(spec string, lookup func(string) (string, bool, bool)) setting {
	at := strings.LastIndexByte(spec, '=')
	if at < 0 {
		return setting{key: spec, here: true, known: true}
	}
	key, name := spec[:at], spec[at+1:]
	if unexpanded(name) {
		return setting{key: key, here: true}
	}
	value, _, ok := lookup(name)
	return setting{key: key, value: value, here: true, known: ok && !unexpanded(value)}
}

// splitAlias is an alias's value as git splits it into words: at white space
// outside quotes, with the quotes taken out and a backslash escaping the
// character after it, except inside single quotes.
func splitAlias(value string) []string {
	var out []string
	var b strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case quote == 0 && strings.IndexByte(" \t\r\n", c) >= 0:
			if started {
				out = append(out, b.String())
				b.Reset()
				started = false
			}
		case quote == 0 && (c == '\'' || c == '"'):
			quote, started = c, true
		case c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(value):
			i++
			b.WriteByte(value[i])
			started = true
		default:
			b.WriteByte(c)
			started = true
		}
	}
	if started {
		out = append(out, b.String())
	}
	return out
}

// shellQuoted is words written for a shell to read back as the same words.
func shellQuoted(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,+@%") == "" {
			quoted[i] = w
			continue
		}
		quoted[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

// unexpanded reports whether a word, as the lexer marked it, holds something
// the shell has yet to work out: a variable, or a substitution, which it marks
// $SUB.
func unexpanded(word string) bool {
	return strings.ContainsAny(word, "$`")
}

// unexpandedProgram reports whether the part of a program word that names the
// program is one the shell has yet to work out: `$G`, `${GIT}`, `"$(command -v
// git)"`. That could be git, and is read as git. `"$VENV/bin/python"` ends in
// a name of its own, and is python.
func unexpandedProgram(word string) bool {
	name := clean(word)
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return unexpanded(name)
}

// shown is a word as a refusal quotes it, with the lexer's mark for a
// substitution written as the shell's.
func shown(word string) string {
	return "`" + strings.ReplaceAll(word, "$SUB", "$(...)") + "`"
}

// gitRules applies the rules that turn on how git will run a command to one
// line's commands, in the order they run.
type gitRules struct {
	s State
	m *memo
	// staged is whether a command earlier in the line wrote the index from
	// another checkout's work tree, or into another checkout's index.
	staged bool
	// aliasText is how much command line aliases have handed the shell so far.
	aliasText int
	// lost is whether the command being judged runs somewhere its words do
	// not show.
	lost bool
	// text is the line, whose words unplacedRepository reads for a change to
	// a repository it hands git.
	text string
}

// gitCommit is what the commit rules need of a git command read as git runs
// it.
type gitCommit struct {
	// words are git's words with the aliases it runs expanded, where that finds
	// a commit the command's own words do not show, or where the program was
	// read as git; nil otherwise.
	words []string
	// asGit is whether the program is a word the shell has yet to expand.
	asGit bool
	// away is whether git is pointed at another checkout, or somewhere that
	// cannot be placed, by something other than its words: its variables,
	// core.worktree, or an earlier command that staged another checkout's
	// files.
	away bool
}

// indexWriters are the git subcommands that write the index.
var indexWriters = map[string]bool{
	"add": true, "stage": true, "rm": true, "mv": true, "update-index": true, "read-tree": true,
	"apply": true, "restore": true, "reset": true, "checkout": true,
}

// check applies the git rules to r, run from dir with e. An alias being
// defined is judged as it would run: the commit gate is left to the command
// that runs it, and only another checkout's commit is refused.
func (j *gitRules) check(r ran, dir string, e *environment, depth int, defining bool, reading assignments) (gitCommit, Finding, bool) {
	words := r.marked
	if len(words) == 0 {
		words = r.words
	}
	if len(words) == 0 {
		return gitCommit{}, Finding{}, false
	}
	asGit := !isGit(words) && unexpandedProgram(words[0]) && !r.expression && !j.s.undecoded
	if !isGit(words) && !asGit {
		f, ok := j.ownProgram(words, r, dir)
		if !ok {
			j.handed(words[0], r, dir, e)
		}
		return gitCommit{}, f, ok
	}
	env, unread := e.settings(r)
	env = append(env, e.handed...)
	if unread == "" {
		unread = configFiles(r, e)
	}
	if unread != "" && !asGit {
		return gitCommit{}, unreadable(unread), true
	}
	lookup := func(name string) (string, bool, bool) { return e.get(r, name) }
	var first gitCommit
	for n, g := range gitReadings(words[1:], env, lookup, j.s.undecoded) {
		c, f, ok := j.judge(g, r, dir, e, words[0], judging{asGit: asGit, depth: depth, defining: defining}, reading)
		if ok {
			return c, f, true
		}
		if n == 0 {
			first = c
		}
	}
	return first, Finding{}, false
}

// judging is how one reading of a git command is being judged: asGit where
// its program is a word the shell has yet to expand, read as git; depth, how
// many aliases deep it stands; and defining where it is an alias being
// defined rather than run.
type judging struct {
	asGit    bool
	depth    int
	defining bool
}

// judge applies the git rules to one reading of a git command.
func (j *gitRules) judge(g gitRead, r ran, dir string, e *environment, program string, how judging, reading assignments) (gitCommit, Finding, bool) {
	asGit, depth, defining := how.asGit, how.depth, how.defining
	c := gitCommit{asGit: asGit}
	// First, so that a subagent's clone it cannot read, or that a worktree or
	// configuration rule would refuse under its own name, is sent to its
	// sandbox all the same.
	if f, ok := j.repositoryOfItsOwn(g, r, dir); ok {
		return c, f, true
	}
	if g.unread != "" {
		return c, unreadGit(g, program, asGit), true
	}
	if !asGit {
		if part := unreadSetting(g.settings); part != "" {
			return c, unreadable(part), true
		}
	}
	here := placeDir(r, dir, g)
	if f, ok := j.subcommand(g, r, here, e, depth, defining, reading); ok {
		return c, f, true
	}
	if f, ok := j.branch(g, r, dir, e, asGit, depth, defining); ok {
		return c, f, true
	}
	places := pointedAt(g, r, e)
	if j.s.led != nil && j.s.led.Rule == "" {
		if f, ok := j.led(g, places, here); ok {
			*j.s.led = f
		}
	}
	if !defining && indexWriters[g.sub] && j.elsewhere(places, here, "ti") {
		j.staged = true
	}
	c.away = j.staged || j.elsewhere(places, here, "dti")
	c.words = wordsToRecord(g, r, asGit)
	return c, Finding{}, false
}

// unreadGit is the refusal of a reading of a git command that could not be
// read: of the program itself where that is what the shell has yet to
// expand, and of what the reading names otherwise.
func unreadGit(g gitRead, program string, asGit bool) Finding {
	if asGit && g.at < len(g.args) && unexpanded(g.args[g.at]) {
		return Finding{
			Rule: "git-command-cannot-be-read",
			Reason: shown(program) + " is not expanded yet, so the hook reads it as git, and " +
				shown(g.args[g.at]) + " would then be git's subcommand",
			Route: "name the program itself, such as `python3`, rather than a variable",
		}
	}
	return unreadable(g.unread)
}

// subcommand applies the rules that go by the subcommand itself, worktree's
// and config's, and then, where an alias hands the shell a command line,
// judges that line. here is where the command works.
func (j *gitRules) subcommand(g gitRead, r ran, here string, e *environment, depth int, defining bool, reading assignments) (Finding, bool) {
	switch g.sub {
	case "worktree":
		if action, reads := worktreeAction(g.args[g.at+1:]); !reads {
			return worktreeFinding(action), true
		}
	case "config":
		if f, ok := j.config(g, r, here, e, depth, reading); ok {
			return f, true
		}
	case "merge-file":
		if _, unknown := mergeFileWrites(g.args[g.at+1:]); unknown != "" {
			return Finding{
				Rule: "git-command-cannot-be-read",
				Reason: "the hook does not know " + shown(unknown) +
					" as an option of `git merge-file`, so it cannot tell whether the command writes its first file",
				Route: "use only the options `git merge-file -h` lists",
			}, true
		}
	}
	if g.script != "" {
		if f, ok := j.script(g.script, r, here, e, g.settings, judging{depth: depth, defining: defining}, reading); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// wordsToRecord are the words the commit rules read in place of the
// command's own, or nil where they read its own: the reading's, where the
// program was read as git, or where an alias expands to a commit the words
// as written do not show.
func wordsToRecord(g gitRead, r ran, asGit bool) []string {
	expanded := append([]string{"git"}, g.args...)
	switch {
	case g.sub == "":
	case asGit:
		return expanded
	case g.aliased && len(r.words) > 1:
		if sub, _, _, _ := gitCall(r.words[1:]); !makesACommit(r.words, sub) && makesACommit(expanded, g.sub) {
			return expanded
		}
	}
	return nil
}

// commit applies the commit rules to a command, read as j.check read it: the
// commit gate and another checkout's, or, for an alias defined now, another
// checkout's alone.
func (j *gitRules) commit(r ran, dir string, c gitCommit, placed, defining bool) (Finding, bool) {
	words := r.words
	if c.words != nil {
		words, placed = c.words, placed && !c.asGit
	}
	if !isGit(words) {
		return Finding{}, false
	}
	if defining {
		sub, _, _, _ := gitCall(words[1:])
		if !makesACommit(words, sub) {
			return Finding{}, false
		}
		return commitElsewhere(words, dir, j.s, c.away)
	}
	return checkCommit(words, dir, placed, j.s, c.away)
}

// script applies the git rules, and the commit rules, to a command line an
// alias hands the shell, with the settings of the git command running it. git
// hands it to sh, on Windows as well.
func (j *gitRules) script(line string, r ran, dir string, e *environment, handed []setting, how judging,
	reading assignments) (Finding, bool) {
	depth, defining := how.depth, how.defining
	if depth >= maxGitDepth {
		return unreadable("an alias's command line, nested deeper than the rules read"), true
	}
	if j.aliasText += len(line) + 1; j.aliasText > maxAliasText {
		// The aliases are spelled out already, so the route is not unreadable's.
		f := unreadable("aliases that hand the shell more command lines than the rules read")
		f.Route = "run what the aliases would run as commands of their own, a few at a time, rather than " +
			"through aliases that run one another"
		return f, true
	}
	runs, t := programsAt(line, false, reading)
	if t.unread != nil {
		return *t.unread, true
	}
	if f, ok := j.sdlcLine(line, runs, defining, reading); ok {
		return f, true
	}
	inner := e.within(r, t, handed)
	for _, sr := range runs {
		inner.record(sr)
		c, f, ok := j.check(sr, dir, inner, depth+1, defining, reading)
		if !sr.extra && len(sr.words) > 0 {
			// Not written down as a commit: the command that runs the alias is
			// the one the recorder reads.
			if f, ok := j.commit(sr, dir, c, false, defining); ok {
				return f, true
			}
		}
		if ok {
			return f, true
		}
	}
	return Finding{}, false
}

// sdlcLine asks the sdlc rules of an alias's command line. Read by the git
// rules alone, `git -c 'alias.r=!sdlc approve US-001' r` ran a person's
// command no rule read. A line being defined, whose use the command does not
// show, is read with one made word after it standing for the use's words, so
// `git config alias.s '!sdlc'` leaves sdlc's command to a word the rules
// cannot see.
func (j *gitRules) sdlcLine(line string, runs []ran, defining bool, reading assignments) (Finding, bool) {
	if defining {
		runs, _ = programsAt(line+" "+cutMark, false, reading)
	}
	for _, sr := range runs {
		var f Finding
		ok := false
		switch {
		case len(sr.words) == 0:
		case sr.extra:
			f, ok = checkReviewer(sr.words, sr.marked, sr.substituted, j.s)
		default:
			f, ok = checkSdlcCommands(sr.words, sr.marked, sr.piped, sr.substituted, j.s)
		}
		if ok {
			return gitAliasFinding(f, defining), true
		}
	}
	return Finding{}, false
}

// gitAliasFinding says how a refusal came from a git alias: where the use's
// words are read as made, what git does with them.
func gitAliasFinding(f Finding, defining bool) Finding {
	if defining {
		f.Reason += "; git puts the words typed after the alias's name at its use after its command line, so the " +
			"alias could run any sdlc command"
		f.Route += "; or write the subcommand into the alias, as `git config alias.st '!sdlc status'`"
		return f
	}
	f.Reason += "; it was read from a git alias's command line, which git hands the shell"
	return f
}

// gitAliasLines are the command lines the git `!` aliases on a line hand the
// shell, read from every source of git's settings the git rules read, with
// a line being defined given one made word for the use's words. HumanDecisions
// reads them, which runs no git rule of its own. unreadAlias is set where an
// alias's value cannot be read, which the git rules refuse in Inspect.
func gitAliasLines(text string, runs []ran, t *subshells, powerShell bool) (lines []string, unreadAlias bool) {
	e := newEnvironment(text, State{PowerShell: powerShell}, t)
	for _, r := range runs {
		e.record(r)
		words := r.marked
		if len(words) == 0 || r.extra || !isGit(words) {
			continue
		}
		env, unread := e.settings(r)
		if unread != "" {
			continue
		}
		lookup := func(name string) (string, bool, bool) { return e.get(r, name) }
		for _, g := range gitReadings(words[1:], env, lookup, false) {
			unreadAlias = unreadAlias || strings.HasPrefix(g.unread, theAlias)
			if g.script != "" {
				lines = append(lines, g.script)
			}
			if g.sub == "config" {
				lines = append(lines, definedAliasLines(g)...)
			}
		}
	}
	return lines, unreadAlias
}

// definedAliasLines are the `!` aliases a `git config` defines, each given
// one made word for the words of a use the line cannot see.
func definedAliasLines(g gitRead) []string {
	var lines []string
	for _, change := range configChanges(g.args[g.at+1:]) {
		if value, ok := strings.CutPrefix(change.value, "!"); ok && strings.HasPrefix(strings.ToLower(change.key), aliasPrefix) {
			lines = append(lines, value+" "+cutMark)
		}
	}
	return lines
}

// config applies the git rules to what `git config` writes: core.worktree and
// core.bare, an include, and an alias, judged as it would run.
func (j *gitRules) config(g gitRead, r ran, dir string, e *environment, depth int, reading assignments) (Finding, bool) {
	for _, change := range configChanges(g.args[g.at+1:]) {
		key := strings.ToLower(change.key)
		switch {
		case change.unread != "":
			return Finding{
				Rule:   "git-command-cannot-be-read",
				Reason: "git config would write what the hook cannot read: " + change.unread,
				Route: "set one value at a time, with the action spelt in full, such as `git config " +
					"--unset <name>`; a person edits a configuration file in their own terminal",
			}, true
		case unexpanded(change.key):
			if j.s.undecoded {
				continue
			}
			return unreadable("the setting " + shown(change.key) + ", whose name the shell has yet to expand"), true
		case key == "core.worktree", key == "core.bare", change.section && key == "core":
			return Finding{
				Rule: "worktree-setting-through-the-tool",
				Reason: "changing " + shown(change.key) + " changes which directory a checkout of this " +
					"repository works in, and it can move the main checkout's work tree",
				Route: "a person changes core.worktree and core.bare in their own terminal; if git says " +
					"this is not a work tree, stop and tell them",
			}, true
		case !change.valued:
		case isInclude(key, change.section):
			return unreadable(shown(change.key) + ", an include, which reads settings from a file the hook does not read"), true
		case !change.section && strings.HasPrefix(key, aliasPrefix):
			if f, ok := j.aliasChange(change, r, dir, e, depth, reading); ok {
				return f, true
			}
		}
	}
	return Finding{}, false
}

// aliasChange judges `git config` defining an alias. One whose value the
// shell has yet to expand is left to the reading that expands it, where there
// is one to come, and is unreadable where there is not.
func (j *gitRules) aliasChange(change configChange, r ran, dir string, e *environment, depth int, reading assignments) (Finding, bool) {
	if unexpanded(change.value) {
		if j.s.undecoded {
			return Finding{}, false
		}
		return unreadable(theAlias + shown(change.key) + ", whose value the shell has yet to expand"), true
	}
	return j.alias(change.value, r, dir, e, depth, reading)
}

// alias judges an alias being defined as it would run: `git config alias.gone
// 'worktree prune'` is refused as `git worktree prune` is.
func (j *gitRules) alias(value string, r ran, dir string, e *environment, depth int, reading assignments) (Finding, bool) {
	if depth >= maxGitDepth {
		return unreadable("an alias nested deeper than the rules read"), true
	}
	if script, ok := strings.CutPrefix(value, "!"); ok {
		return j.script(script, r, dir, e, nil, judging{depth: depth + 1, defining: true}, reading)
	}
	words := append([]string{"git"}, splitAlias(value)...)
	run := ran{words: words, marked: words, group: r.group, env: r.env}
	c, f, ok := j.check(run, dir, e, depth+1, true, reading)
	if ok {
		return f, true
	}
	return j.commit(run, dir, c, false, true)
}

// isInclude reports whether a setting, or with section a section, is an
// include: `include.path`, or `includeIf.<condition>.path`.
func isInclude(key string, section bool) bool {
	if section {
		return key == "include" || strings.HasPrefix(key, "includeif")
	}
	return strings.HasPrefix(key, "include.") || strings.HasPrefix(key, "includeif.")
}

// unreadSetting is a setting the command line gives git that cannot be read,
// or "": one whose name the shell has yet to expand, an include, or an alias
// whose value cannot be read, which is refused where it is given whether or
// not it is run.
func unreadSetting(settings []setting) string {
	for _, s := range settings {
		if !s.here {
			continue
		}
		key := strings.ToLower(s.key)
		switch {
		case unexpanded(s.key):
			return "the setting " + shown(s.key) + ", whose name the shell has yet to expand"
		case isInclude(key, false):
			return shown(s.key) + ", an include, which reads settings from a file the hook does not read"
		case strings.HasPrefix(key, aliasPrefix) && !s.known:
			return theAlias + shown(s.key) + ", whose value cannot be read"
		}
	}
	return ""
}

// notOnlyARead reports a git read, by its subcommand and the words after it,
// that is asked to do more than read: a diff-family command given
// `--output`, which writes the file it names, or a grep given `-O`, in a
// bundle or as any start of `--open-files-in-pager` from `--op`, which runs
// its value on the files it finds. git grep takes abbreviations: `git grep
// --open=echo X` and `git grep -iOecho x` each ran echo. diff, log and show
// refuse an abbreviated `--outp`.
func notOnlyARead(sub string, args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if writesOut(sub, a) {
			return true
		}
	}
	return false
}

// writesOut reports an option that makes a read write a file or run a
// program: grep's `-O` and `--open-files-in-pager`, and any other read's
// `--output`.
func writesOut(sub, a string) bool {
	name, _, _ := strings.Cut(a, "=")
	switch {
	case sub == "grep" && strings.HasPrefix(a, "--"):
		return len(name) >= len("--op") && abbreviates(name, "--open-files-in-pager")
	case sub == "grep" && strings.HasPrefix(a, "-"):
		// What follows a letter that takes a value is that value.
		i := strings.IndexAny(a[1:], "OefABCm")
		return i >= 0 && a[1+i] == 'O'
	}
	return sub != "grep" && name == "--output"
}

// unreadable is the refusal of a git command the hook cannot read.
func unreadable(part string) Finding {
	return Finding{
		Rule:   "git-command-cannot-be-read",
		Reason: "git would run something the hook cannot read: " + part,
		Route:  "spell git's subcommand and any alias out in the command itself, with no include or configuration file",
	}
}

// worktreeAction is what `git worktree` is asked to do, and whether that only
// reads: `list`, or asking for help. With no action git prints its usage.
func worktreeAction(rest []string) (string, bool) {
	for _, a := range rest {
		switch {
		case a == "-h" || a == "--help":
			return a, true
		case strings.HasPrefix(a, "-"):
		default:
			return a, a == "list"
		}
	}
	return "", true
}

func worktreeFinding(action string) Finding {
	return Finding{
		Rule: "worktree-through-the-tool",
		Reason: "`git worktree " + strings.ReplaceAll(action, "$SUB", "$(...)") + "` makes, moves or takes away a " +
			"checkout of this repository, and each story is held in the checkout git lists for it",
		Route: "`sdlc start` makes a story's worktree; a person adds, removes, prunes or repairs one in their " +
			"own terminal; to read another branch, use `git show <branch>:<path>` or `git diff <branch>`",
	}
}

// configChange is one change `git config` makes.
type configChange struct {
	key, value string
	// valued is whether it gives the setting a value, rather than taking one
	// away.
	valued bool
	// section is whether key is a section, removed or renamed.
	section bool
	// unread is a change the hook cannot read, said as a refusal says it, or
	// "".
	unread string
}

// configChanges are the settings a `git config` command writes or takes away,
// and the sections it removes or renames, in the syntax before git 2.46 and
// after. A read changes nothing. An edit of git's own configuration, or an
// option the hook cannot tell from one that writes, is a change of its own,
// with what it is in unread. An edit of a file named by `--file` or `-f` is
// left to the rules on writing that file (configWrites).
func configChanges(args []string) []configChange {
	words, action, file := configWords(args)
	if action == "" && len(words) > 0 && configSubcommands[words[0]] {
		action, words = words[0], words[1:]
	}
	switch {
	case strings.HasPrefix(action, "?"):
		return []configChange{{unread: "the option " + shown(action[1:]) + ", which could be more than one of " +
			"git config's options, one of which writes"}}
	case (action == "--edit" || action == "edit") && !file:
		return []configChange{{unread: "`git config " + action + "`, which writes whatever the editor leaves in " +
			"git's configuration"}}
	}
	switch action {
	case "", "--add", "--replace-all", "set":
		if len(words) >= 2 {
			return []configChange{{key: words[0], value: words[1], valued: true}}
		}
	case "--unset", "--unset-all", "unset":
		if len(words) >= 1 {
			return []configChange{{key: words[0]}}
		}
	case "--remove-section", "remove-section":
		if len(words) >= 1 {
			return []configChange{{key: words[0], section: true}}
		}
	case "--rename-section", "rename-section":
		if len(words) >= 2 {
			return []configChange{{key: words[0], section: true}, {key: words[1], section: true, valued: true}}
		}
	}
	return nil
}

// configWords are the words of a `git config` command that are not options
// or their values, the action it spells as an option, the last where it
// spells more than one, and whether it names a file with `--file` or `-f`.
//
// git takes any unambiguous start of a long option, and letters bundled after
// one dash: `git config --rename-sec bar core` renamed a section into core,
// and `git config -ze` opened an editor, while the hook read neither (code
// review, security F-2). An action spelt by a start that git would find
// ambiguous, where one of the options it could be writes, comes back as "?"
// and the word.
func configWords(args []string) (words []string, action string, file bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, glued := strings.Cut(a, "=")
		switch {
		case a == "--":
			words = append(words, args[i+1:]...)
			i = len(args)
		case strings.HasPrefix(a, "-") && len(a) > 1:
			o := configLetters(a[1:])
			if strings.HasPrefix(a, "--") {
				o = configLongWord(name, glued)
			}
			if o.action != "" {
				action = o.action
			}
			file = file || o.file
			if o.valued {
				i++
			}
		default:
			words = append(words, a)
		}
	}
	return words, action, file
}

// configWord is how configWords reads one option word: the action it spells,
// whether it names a file, and whether its value is still to come in the next
// word.
type configWord struct {
	action       string
	file, valued bool
}

// configLongWord reads a long option, by name and whether its value is glued
// to it, by configLong: an abbreviation is the option it starts, where it
// starts one, and unsure where it starts more than one and one writes.
func configLongWord(name string, glued bool) configWord {
	full, write := name, false
	if _, known := configLong[name]; !known {
		var found []string
		for option, kind := range configLong {
			if abbreviates(name, option) {
				found = append(found, option)
				write = write || kind == configWrite
			}
		}
		if len(found) == 1 {
			full = found[0]
		} else if write {
			return configWord{action: "?" + name}
		}
	}
	switch {
	case configValued[full]:
		return configWord{file: full == "--file", valued: !glued}
	case configLong[full] != configNoAction:
		return configWord{action: full}
	}
	return configWord{}
}

// configLetters reads letters bundled after one dash: the action the last of
// -l and -e spells, and whether -f or -t, which take a value, ends the bundle
// with its value still to come in the next word.
func configLetters(letters string) configWord {
	var o configWord
	for i := range len(letters) {
		switch letters[i] {
		case 'l':
			o.action = "--list"
		case 'e':
			o.action = "--edit"
		case 'f', 't':
			o.file = o.file || letters[i] == 'f'
			o.valued = i == len(letters)-1
			return o
		}
	}
	return o
}

// configValued are git config's long options that take a value.
var configValued = map[string]bool{
	"--file": true, "--blob": true, "--type": true, "--default": true, "--comment": true,
	"--value": true, "--url": true,
}

// configSubcommands are the actions git 2.46 spells as subcommands. A setting
// always has a dot in it, so none of these is one.
var configSubcommands = map[string]bool{
	"list": true, "get": true, "set": true, "unset": true, "rename-section": true, "remove-section": true,
	"edit": true,
}

// placeRef is a place a git command is pointed at: 'd' its repository, 't' its
// work tree, 'i' its index; by is what pointed it there, as a refusal names it,
// and line whether the command line gives it, rather than the environment the
// session started with.
type placeRef struct {
	value string
	kind  byte
	by    string
	line  bool
}

// gitOnlyReads are the subcommands that read and write nothing, which may be
// led anywhere: to look at the story's files from elsewhere is what a lead
// is for.
var gitOnlyReads = map[string]bool{
	"status": true, "diff": true, "log": true, "show": true, "ls-files": true, "grep": true,
	"rev-parse": true, "cat-file": true, "diff-tree": true, "diff-index": true, "diff-files": true,
}

// ledRoute is what to do about git led into the project or another checkout.
const ledRoute = "run git in the checkout it works on, without `--work-tree`, `-c core.worktree`, `GIT_DIR`, " +
	"`GIT_COMMON_DIR`, `GIT_WORK_TREE` or `GIT_INDEX_FILE`; in your sandbox, git works on the sandbox as it " +
	"stands; to look at the story's files from elsewhere, a read such as `git diff` or `git show` without " +
	"`--output` goes through"

// led refuses a git command that its variables, its options or core.worktree
// lead into the project or another checkout of its repository, unless it only
// reads. A work tree is led unless it is the directory git runs in, a
// repository unless it is that directory's .git, and an index always. From
// another repository, `git --work-tree=<WT> checkout -- .` overwrote the
// story worktree's files with that repository's copies, and from a sandbox
// `GIT_INDEX_FILE=<WT's index> git rm --cached` changed what the story's next
// commit takes.
func (j *gitRules) led(g gitRead, places []placeRef, here string) (Finding, bool) {
	if j.s.Shared == nil && j.s.Resolve == nil {
		return Finding{}, false
	}
	sub := g.sub
	if gitOnlyReads[sub] && !notOnlyARead(sub, g.args[min(g.at+1, len(g.args)):]) {
		return Finding{}, false
	}
	program := "`git " + sub + "`"
	if sub == "" {
		program = "git"
	}
	if f, ok := j.unplacedRepository(program, places, here, g.args); ok {
		return f, true
	}
	// A commit writes no file of the work tree it reads, and is the commit
	// rules' to judge: one in another repository may read the project.
	if sub == "commit" {
		return Finding{}, false
	}
	for _, p := range places {
		if where, ok := j.ledTo(p, here); ok {
			return ledFinding(sub, p, where), true
		}
	}
	return Finding{}, false
}

// unplacedRepository refuses git, or a program that runs it, given by the
// command line a repository no other rule places: not the one where git runs,
// the project, the agent's own sandbox or another checkout. The landings read
// a git directory as the disk holds it before the command runs, so one that
// takes this repository's branches only once the command has run, made by it
// or written into by a word of it, is refused as one the hook cannot read. A
// subagent is given no such repository at all, since it works in its sandbox
// (US-127, verifier F-8). own is the words of git's own command, which name
// paths in the repository rather than files the command writes.
//
// A word of another command is placed where that command runs, which the
// path walk follows through each `cd` and subshell, so what is left for it is
// noted in State.gitDirs. Read against where git runs, `cd w && printf … >
// ../d/commondir && cd .. && git --git-dir=d update-ref refs/heads/main <sha>`
// moved trunk from the main conversation (US-127, verifier F-11).
func (j *gitRules) unplacedRepository(program string, places []placeRef, here string, own []string) (Finding, bool) {
	for _, p := range places {
		c, ok := j.elsewhereRepository(p, here)
		if !ok {
			continue
		}
		given := program + " would run with its repository given by " + p.by + " as " + shown(p.value)
		switch {
		case j.s.FromSubagent:
			return unplacedFinding(given+", which is neither the directory git runs in nor your sandbox's, so the "+
				"hook cannot tell whose branches it would change",
				"work in your sandbox with git as it stands, without `--git-dir`, `GIT_DIR` or `GIT_COMMON_DIR`"), true
		case j.lost && !isAbsolute(c):
			// git runs where the walk lost its place, so a relative directory
			// could be any.
			return unplacedFinding(given+", from a directory the hook cannot place, so it cannot tell which "+
				"directory that is or whose branches git would find in it", unplacedLostRoute), true
		case j.s.disk.Entries != nil && j.s.disk.Entries(c).Missing:
			return unplacedFinding(given+", which is not there yet, so the hook cannot tell whose branches git "+
				"would find in it", unplacedRoute), true
		}
		if w, ok := namedInside(j.text, c, here, own); ok {
			return unplacedFinding(given+", and the command also names "+shown(w)+" inside it, which can change "+
				"what git finds there before git runs, so the hook cannot tell whose branches it would change",
				unplacedRoute), true
		}
		j.ask(c, given, own)
	}
	return Finding{}, false
}

// ask notes c, a git directory given that the path walk is to judge the
// line's words against, once.
func (j *gitRules) ask(c, given string, own []string) {
	asked := j.s.gitDirs
	if asked == nil || slices.ContainsFunc(*asked, func(a gitDirAsked) bool { return a.dir == c && a.given == given }) {
		return
	}
	a := gitDirAsked{dir: c, given: given, own: own, real: j.s.disk.Real}
	if a.real != nil {
		a.onDisk = a.real(c)
	}
	*asked = append(*asked, a)
}

// gitDirAsked is a git directory, dir, that the line gives a writing git and
// no rule places, for the path walk to judge each word of the line against
// from where its own command runs. given opens the refusal; own is git's own
// words; real is Disk.Real, where the hook reads the disk, and onDisk what it
// says of dir, so that a word through a link the disk already holds is read
// where it leads.
type gitDirAsked struct {
	dir, given, onDisk string
	own                []string
	real               func(string) string
}

// holds reports whether p, absolute, names the git directory or a path in
// it, as written or as the disk leads it.
func (a gitDirAsked) holds(p string) bool {
	return holdsPath(a.dir, p) || a.onDisk != "" && !strings.ContainsAny(p, "*?[") && holdsPath(a.onDisk, a.real(p))
}

// above reports whether p, absolute, is the git directory or a directory
// above it, as written or as the disk leads it.
func (a gitDirAsked) above(p string) bool {
	return holdsPath(p, a.dir) || a.onDisk != "" && holdsPath(a.real(p), a.onDisk)
}

// fills is the refusal of a command other than git that can write in the git
// directory without naming a path in it: a copy or an extraction into it or
// into a directory above it, or one that makes a link, through which a later
// word leads anywhere. Asked of the names alone, `cp -R t/. .`, with
// t/d/commondir made earlier in the line, wrote d/commondir, and `ln -s . L &&
// printf … > L/d/commondir` wrote it through a link the disk did not yet hold.
func (a gitDirAsked) fills(words []string, line string, carried func(string) string, from wordsFrom) (Finding, bool) {
	if len(words) == 0 || isGit(words) {
		return Finding{}, false
	}
	name := base(words[0])
	if makesALink(name, words[1:]) {
		return a.refusal(shown(name) + " makes a link, through which a later word can lead into that directory")
	}
	var into []string
	if _, to, _, ok := copyArguments(words); ok {
		into = append(into, to)
	}
	if _, to, ok := bundleTarget(name, words[1:]); ok {
		into = append(into, to)
	}
	if e, ok := extractionOf(words, line, carried); ok {
		into = append(into, e.into...)
	}
	for _, d := range into {
		if p, ok := from.placed(clean(d)); !ok || strings.ContainsAny(p, "*?[{") || a.holds(p) || a.above(p) {
			return a.refusal(shown(name) + " writes into " + shown(d) + ", which is that directory, one above it, or " +
				"one the hook cannot place")
		}
	}
	return Finding{}, false
}

// refusal refuses the line, where what is how it may change the git
// directory before git runs.
func (a gitDirAsked) refusal(what string) (Finding, bool) {
	return unplacedFinding(a.given+", and "+what+"; that can change what git finds there before git runs, so the "+
		"hook cannot tell whose branches it would change", unplacedRoute), true
}

// placed is c, a word read from f, as an absolute path, and true; or false
// where the hook cannot place it: the shell fills it in, or it is relative
// and the walk lost its place.
func (f wordsFrom) placed(c string) (string, bool) {
	switch {
	case unexpanded(c) || strings.HasPrefix(c, "~"):
		return "", false
	case isAbsolute(c):
		return c, true
	case f.lost:
		return "", false
	}
	return f.dir + "/" + c, true
}

// makesALink reports whether the program name, given args, makes a symbolic
// link or a junction.
func makesALink(name string, args []string) bool {
	switch name {
	case "mklink":
		return true
	case "ln", "gln", "cp", "gcp":
		for _, a := range args {
			if a == "--" {
				return false
			}
			if strings.HasPrefix(a, "--sy") || !strings.HasPrefix(a, "--") && strings.HasPrefix(a, "-") &&
				strings.ContainsRune(a, 's') {
				return true
			}
		}
	case "new-item", "ni":
		return slices.ContainsFunc(args, func(a string) bool {
			f := pathrules.Fold(a)
			return strings.Contains(f, "symboliclink") || strings.Contains(f, "junction")
		})
	}
	return false
}

// unplacedLostRoute is what to do about a git directory given from, or a word
// named from, a directory the hook could not place.
const unplacedLostRoute = "spell the `cd` with the directory written out and give git its directory by its full path, " +
	"or make or change the git directory in one command and run git in the next"

// placeGitDirs refuses, as led's finding, a line that names a path in a git
// directory it gives a writing git (State.gitDirs), each word read from where
// its own command runs, at, and each redirection from where the shell is. A
// word the hook cannot place counts as one that may: one the shell fills in,
// or one read from where the walk lost its place. A word naming the directory
// itself counts too, since a copy or a find given it writes inside it. A `cd`
// writes nothing by its words, and git's own words name its repository.
func (w *pathWalk) placeGitDirs(words, redirects []string, run invocation, found foundFind, at string, atLost bool) {
	s := w.s
	if s.gitDirs == nil || len(*s.gitDirs) == 0 || s.led == nil || s.led.Rule != "" {
		return
	}
	lists := [][]string{words, run.words}
	for _, o := range run.others {
		lists = append(lists, o.words)
	}
	if found.more {
		lists = append(lists, found.words)
	}
	// A program env -C sends elsewhere is read from both places.
	shell, program := wordsFrom{w.dir, w.lost}, wordsFrom{at, atLost}
	for _, a := range *s.gitDirs {
		if f, ok := a.segment(lists, redirects, w.command, s.Carried, shell, program); ok {
			*s.led = f
			return
		}
	}
}

// wordsFrom is where a segment's words are read from, and whether the walk
// lost its place there.
type wordsFrom struct {
	dir  string
	lost bool
}

// segment is placeGitDirs for one git directory: the redirections read from
// where the shell is, each reading's words from where the program runs and
// from where the shell is.
func (a gitDirAsked) segment(lists [][]string, redirects []string, line string, carried func(string) string,
	shell, program wordsFrom) (Finding, bool) {
	for _, r := range redirects {
		if f, ok := a.named(r, shell, true); ok {
			return f, true
		}
	}
	// The wrappers' words, the first reading's, are where the shell is.
	from := []wordsFrom{shell}
	for i, list := range lists {
		if i == 1 && program != shell {
			from = []wordsFrom{program, shell}
		}
		if f, ok := a.namedBy(list, from...); ok {
			return f, true
		}
		if f, ok := a.fills(list, line, carried, program); ok {
			return f, true
		}
	}
	return Finding{}, false
}

// namedBy is placeGitDirs for one reading of a segment's words.
func (a gitDirAsked) namedBy(words []string, from ...wordsFrom) (Finding, bool) {
	if len(words) == 0 {
		return Finding{}, false
	}
	if _, moves := changedDir("", words); moves {
		return Finding{}, false
	}
	git := isGit(words)
	for i, word := range words {
		if i == 0 && !strings.ContainsAny(word, `/\`) || git && slices.Contains(a.own, word) {
			continue
		}
		for _, at := range from {
			if f, ok := a.named(word, at, !git); ok {
				return f, true
			}
		}
	}
	return Finding{}, false
}

// named is the refusal where word, read from where, may name a path in the git
// directory or the directory itself. filled is whether a word the shell fills
// in counts as one that may: git's own words are its rules' to read.
func (a gitDirAsked) named(word string, from wordsFrom, filled bool) (Finding, bool) {
	for _, n := range append(namedBy(word), wordsIn(word)...) {
		for _, b := range braces(n) {
			c := clean(b)
			p, ok := from.placed(c)
			switch {
			case c == "" || !ok && !filled && (unexpanded(c) || strings.HasPrefix(c, "~")):
			case !ok:
				return a.refusal("the command also names " + shown(word) + ", which the shell fills in or which is " +
					"read after a `cd` the hook cannot follow, so it may be a path in that directory")
			case a.holds(p):
				return a.refusal("the command also names " + shown(word) + ", a path in that directory or the " +
					"directory itself")
			}
		}
	}
	return Finding{}, false
}

// holdsPath reports whether p, a path or a glob, may name dir or a path inside
// it, compared as the filesystem folds names. A `*` matches a leading dot
// here, as it does under dotglob, which the line could set. Both are cleaned
// here: a placed word keeps its `..` for Disk.Real, which climbs from where a
// link leads, and uncleaned, `cp ../m ..` from w placed its destination at
// w/.., which was no directory above the git directory.
func holdsPath(dir, p string) bool {
	if dir == "" || p == "" {
		return false
	}
	dir, p = path.Clean(dir), path.Clean(p)
	if !strings.ContainsAny(p, "*?[") {
		fp, fd := pathrules.Fold(p), pathrules.Fold(dir)
		return fp == fd || strings.HasPrefix(fp, strings.TrimSuffix(fd, "/")+"/")
	}
	ps, ds := strings.Split(p, "/"), strings.Split(dir, "/")
	for i, d := range ds {
		if i >= len(ps) {
			return false
		}
		q := pathrules.Fold(ps[i])
		if strings.Contains(q, "**") {
			return true
		}
		ok, err := path.Match(strings.ReplaceAll(q, "[!", "[^"), pathrules.Fold(d))
		if err == nil && !ok {
			return false
		}
	}
	return true
}

// elsewhereRepository is where p, a repository the command line gives git run
// from here, is, and true, where it is somewhere no other rule places: not
// where git runs, the project, the agent's own sandbox or another checkout. A
// value the shell has yet to expand is led's and the commit rules' to judge.
func (j *gitRules) elsewhereRepository(p placeRef, here string) (string, bool) {
	c := clean(p.value)
	if p.kind != 'd' || !p.line || c == "" || p.value == unknownValue || strings.ContainsAny(c, "$`%") ||
		shellDirectory(c) {
		return "", false
	}
	if !isAbsolute(c) && !strings.HasPrefix(c, "~") {
		c = path.Join(here, c)
	}
	if j.sameDir(c, path.Join(here, ".git")) || j.s.Resolve != nil && j.s.Resolve(c) != "" ||
		len(j.m.shared(j.s, c)) > 0 {
		return "", false
	}
	return c, true
}

// unplacedRoute is what to do about a repository the hook could not place.
const unplacedRoute = "make or change the git directory in one command and run git on it in the next, so " +
	"that the hook reads it as it is on disk"

func unplacedFinding(reason, route string) Finding {
	return Finding{Rule: "git-command-cannot-be-read", Reason: reason, Route: route}
}

// namedInside is the first word of text, read against here, that names a
// path inside dir, other than one of own's.
func namedInside(text, dir, here string, own []string) (string, bool) {
	for _, w := range wordsIn(text) {
		if slices.Contains(own, w) || unexpanded(w) {
			continue
		}
		abs := w
		if !isAbsolute(abs) && !strings.HasPrefix(abs, "~") {
			abs = path.Join(here, abs)
		}
		if strings.HasPrefix(path.Clean(abs), dir+"/") {
			return w, true
		}
	}
	return "", false
}

// ledTo is where p leads git run from here, the project or another checkout,
// and true; or "" and true where p is a value the shell has yet to expand,
// which could be either; or false where it leads git to neither.
func (j *gitRules) ledTo(p placeRef, here string) (string, bool) {
	c := clean(p.value)
	if c == "" || p.value == unknownValue || strings.ContainsAny(c, "$`%") || shellDirectory(c) {
		return "", true
	}
	if !isAbsolute(c) && !strings.HasPrefix(c, "~") {
		c = path.Join(here, c)
	}
	where := j.landsIn(p.kind, c, here)
	return where, where != ""
}

// handed notes, for the refusal led makes last, a program other than git run
// with a place set on the line for git that leads into the project or another
// checkout: whatever git that program runs, as a function, a sourced file, a
// script, a shell or a build does, runs with it. Judged at git's own words
// alone, `f() { git checkout -f -- a.go; }; GIT_WORK_TREE=<WT> f` overwrote the
// story worktree's work from a sandbox, since git in the body is written with
// nothing in front of it (US-127, verifier F-7). Only what the line sets is
// read: the session's own environment is a person's, and git reads it the
// same with or without the program.
func (j *gitRules) handed(program string, r ran, dir string, e *environment) {
	if j.s.led == nil || j.s.led.Rule != "" || j.s.Shared == nil && j.s.Resolve == nil || runsNothing(program) {
		return
	}
	here, _ := ranIn(r, dir)
	places := handedPlaces(r, e)
	if f, ok := j.unplacedRepository(shown(program), places, here, nil); ok {
		*j.s.led = f
		return
	}
	for _, p := range places {
		if where, ok := j.ledTo(p, here); ok {
			*j.s.led = handedFinding(program, p, where)
			return
		}
	}
}

// runsNothing reports whether program is a builtin that starts no other
// program, so that a place set for git means nothing to it: `export
// GIT_WORK_TREE=<WT>; git status` is a read, judged at git.
func runsNothing(program string) bool {
	p := base(program)
	switch p {
	case "unset", "set", "shopt", "cd", "pushd", "popd", "true", "false", ":", "echo", "printf", "test", "[", "read":
		return true
	}
	return declareFamily(p)
}

// handedPlaces are the places the command line sets for git that a program
// run as r passes on to any git it runs: GIT_DIR, GIT_COMMON_DIR,
// GIT_WORK_TREE and GIT_INDEX_FILE, and core.worktree in git's configuration
// variables.
func handedPlaces(r ran, e *environment) []placeRef {
	var out []placeRef
	for _, v := range gitPlaceVariables {
		if value, here, ok := e.get(r, v.name); ok && here {
			out = append(out, placeRef{value, v.kind, "`" + v.name + "`", true})
		}
	}
	settings, _ := e.settings(r)
	for _, s := range settings {
		if s.here && strings.EqualFold(s.key, "core.worktree") {
			value := s.value
			if !s.known {
				value = unknownValue
			}
			out = append(out, placeRef{value, 't', "`core.worktree`", true})
		}
	}
	return out
}

// handedFinding is the refusal of program, run with p leading git into where,
// or, where is "", with p a value the shell has yet to expand.
func handedFinding(program string, p placeRef, where string) Finding {
	if where == "" {
		return ledFinding("", p, "")
	}
	return Finding{
		Rule: ruleLoopState,
		Reason: shown(program) + " would run with " + p.by + " leading git into " + where + ": any git it runs, " +
			"as a function, a sourced file, a script or a shell does, works there and can change that checkout's " +
			"files, index or branches",
		Route: ledRoute,
	}
}

// landsIn is where a place of kind at c lands, the project or another
// checkout, or "" where it is not led there. Neither the story's own sandbox
// nor its git directory is either.
func (j *gitRules) landsIn(kind byte, c, here string) string {
	resolve := func(p string) bool { return j.s.Resolve != nil && j.s.Resolve(p) != "" }
	landings := j.m.shared(j.s, c)
	shared := slices.ContainsFunc(landings, outsideSandboxGit)
	// The project's own git directory, outside it in a linked worktree, is
	// where git run in the project goes anyway; from anywhere else it leads.
	if shared && !slices.ContainsFunc(landings, notOwn) && (here == "" || resolve(path.Join(here, ".git"))) {
		shared = false
	}
	switch kind {
	case 't':
		switch {
		case j.sameDir(c, here):
		case resolve(path.Join(c, ".git")):
			return "the project"
		case shared:
			return "another checkout of this repository"
		}
	default:
		switch {
		case kind == 'd' && j.sameDir(c, path.Join(here, ".git")):
		case resolve(c):
			return "the project"
		case shared:
			return "another checkout of this repository"
		}
	}
	return ""
}

// sameDir reports whether c and here name one directory, by their spelling,
// a relative one read against the project: in the project, where here is
// "", `git --work-tree=. checkout` and `GIT_DIR=<project>/.git` were read
// as led into it.
func (j *gitRules) sameDir(c, here string) bool {
	abs := func(p string) string {
		p = clean(p)
		if j.s.Root != "" && !isAbsolute(p) && !strings.HasPrefix(p, "~") {
			return path.Join(j.s.Root, p)
		}
		return path.Clean(p)
	}
	return abs(c) == abs(here)
}

// ledFinding is the refusal of git led into where by p, or, where is "",
// by a value the shell has yet to expand.
func ledFinding(sub string, p placeRef, where string) Finding {
	program := "`git " + sub + "`"
	if sub == "" {
		program = "git"
	}
	if where == "" {
		return Finding{
			Rule: ruleLoopState,
			Reason: p.by + " is given as " + shown(p.value) + ", which the shell has yet to expand, so the hook " +
				"cannot tell that it is not the story's worktree",
			Route: ledRoute + "; name the directory itself rather than a variable",
		}
	}
	what := map[byte]string{
		't': "its work tree led into " + where + " by " + p.by + ", and overwrite its files with another " +
			"repository's copies of them",
		'd': "its repository led into " + where + " by " + p.by + ", and change that repository's branches, " +
			"index or files",
		'i': "its index led into " + where + " by " + p.by + ", so it would change what the story's next commit takes",
	}[p.kind]
	return Finding{Rule: ruleLoopState, Reason: program + " would run with " + what, Route: ledRoute}
}

// gitPlaceVariables are the variables that point git at a place, and the
// kind of place each points it at. GIT_COMMON_DIR is a repository: from a
// sandbox, with it naming the main repository's .git, `git update-ref
// refs/heads/<trunk>` moves trunk there.
var gitPlaceVariables = []struct {
	name string
	kind byte
}{{"GIT_DIR", 'd'}, {"GIT_COMMON_DIR", 'd'}, {"GIT_WORK_TREE", 't'}, {"GIT_INDEX_FILE", 'i'}}

// pointedAt is every place git is pointed at other than by the directory it
// runs in: GIT_DIR, GIT_COMMON_DIR, GIT_WORK_TREE and GIT_INDEX_FILE,
// core.worktree however it is given, and --git-dir and --work-tree as written.
func pointedAt(g gitRead, r ran, e *environment) []placeRef {
	var out []placeRef
	for _, v := range gitPlaceVariables {
		if value, here, ok := e.get(r, v.name); ok {
			out = append(out, placeRef{value, v.kind, "`" + v.name + "`", here})
		}
	}
	for _, s := range g.settings {
		if strings.EqualFold(s.key, "core.worktree") {
			value := s.value
			if !s.known {
				value = unknownValue
			}
			out = append(out, placeRef{value, 't', "`core.worktree`", s.here})
		}
	}
	args := g.args[:g.at]
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == optGitDir && i+1 < len(args):
			i++
			out = append(out, placeRef{args[i], 'd', "`--git-dir`", true})
		case a == optWorkTree && i+1 < len(args):
			i++
			out = append(out, placeRef{args[i], 't', "`--work-tree`", true})
		case strings.HasPrefix(a, optGitDirEquals):
			out = append(out, placeRef{strings.TrimPrefix(a, optGitDirEquals), 'd', "`--git-dir`", true})
		case strings.HasPrefix(a, "--work-tree="):
			out = append(out, placeRef{strings.TrimPrefix(a, "--work-tree="), 't', "`--work-tree`", true})
		case a == "-C" || a == "-c" || a == optNamespace || a == optConfigEnv || a == optAttrSource:
			i++
		}
	}
	return out
}

// elsewhere reports whether a place of one of kinds lands in another checkout
// of the repository, or cannot be placed at all, where there are other
// checkouts. The project's own git directory, outside it in a linked
// worktree, is its own.
func (j *gitRules) elsewhere(places []placeRef, dir, kinds string) bool {
	if j.s.Shared == nil {
		return false
	}
	for _, p := range places {
		if strings.IndexByte(kinds, p.kind) < 0 {
			continue
		}
		c := clean(p.value)
		if c == "" || strings.ContainsAny(c, "$`%") || shellDirectory(c) {
			return true
		}
		if !isAbsolute(c) && !strings.HasPrefix(c, "~") {
			c = path.Join(dir, c)
		}
		if slices.ContainsFunc(j.m.shared(j.s, c), notOwn) {
			return true
		}
	}
	return false
}

// placeDir is the directory a git command run from dir works in: where env -C
// sends it, and then its own -C.
func placeDir(r ran, dir string, g gitRead) string {
	dir, _ = ranIn(r, dir)
	return gitPlace(append([]string{"git"}, g.args...), dir)
}

// ranIn is the directory a command run from dir works in, once env -C, or a
// wrapper's option like it, has sent it on, and false where the words do not
// show where that is. Such a directory is "", the project, as gitPlace reads
// `git -C "$D"`: somewhere this cannot know is not another checkout.
func ranIn(r ran, dir string) (string, bool) {
	if r.chdir == "" {
		return dir, true
	}
	switch c := clean(r.chdir); {
	case strings.ContainsAny(c, "$`%*?[") || shellDirectory(c):
		return "", false
	case isAbsolute(c) || strings.HasPrefix(c, "~"):
		return c, true
	default:
		return path.Join(dir, c), true
	}
}
