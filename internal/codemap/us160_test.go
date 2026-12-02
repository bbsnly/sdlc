package codemap

// US-160: CODEMAP.md is a map again. It opens with one table of every package
// and holds after it only short sections for the places whose location a
// reader cannot guess (AC-1); `sdlc codemap write` and `sdlc remap` keep
// working on that shape (AC-2); and a test fails when the file grows past a
// line count the project sets, naming the longest sections (AC-5).
//
// These rows read the repository's own CODEMAP.md, so they hold the file the
// agents read and not a fixture of it. A section is counted as codemap.read
// defines one, a "## " line up to the line before the next "# " or "## "
// heading outside a fenced block, the heading included and the blank lines
// that separate it from the next section left out (US-160 D-5). The first
// section is the package table and is exempt from the twelve lines, because it
// has a row for each of some thirty packages.
//
// The cap is a constant here and not a configuration key: a frozen test is
// something only a person can change, so a bookkeeper that pushes the file back
// over it one landing at a time cannot raise it (US-160 D-1).

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	us160Map = "../../CODEMAP.md"
	// us160MaxLines is the story's target for the whole file, and the line
	// count AC-5's test fails above.
	us160MaxLines = 350
	// us160MaxSection is AC-1's twelve lines for a section after the table.
	us160MaxSection = 12
	// us160MaxPreamble bounds what stands before the first section, so the
	// table is what the file opens with and not an essay.
	us160MaxPreamble = 12
	// us160MaxTableProse bounds the lines of the table's section that are not
	// rows: a sentence or two on what the table is.
	us160MaxTableProse = 4
	// us160MaxRowCell is the longest "one line" a package's row may hold.
	us160MaxRowCell = 160
)

type us160Section struct {
	heading string
	lines   []string // the heading line and the lines under it, blank lines at the end left out
}

// us160Lines is doc's lines, without the empty one a closing newline leaves.
func us160Lines(doc string) []string {
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// us160Read splits a map into what stands before its first section and its
// sections.
func us160Read(doc string) (preamble []string, sections []us160Section) {
	fenced := false
	current := -1
	for _, line := range us160Lines(doc) {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")) {
			current = -1
			if heading, ok := strings.CutPrefix(line, "## "); ok {
				sections = append(sections, us160Section{heading: strings.TrimSpace(heading)})
				current = len(sections) - 1
			}
		}
		switch {
		case current >= 0:
			sections[current].lines = append(sections[current].lines, line)
		case len(sections) == 0:
			preamble = append(preamble, line)
		}
	}
	for i := range sections {
		l := sections[i].lines
		for len(l) > 0 && strings.TrimSpace(l[len(l)-1]) == "" {
			l = l[:len(l)-1]
		}
		sections[i].lines = l
	}
	return preamble, sections
}

// us160Report is what a map over the cap says: its size and the n longest
// sections by name, longest first. It is empty for a map within the cap.
func us160Report(doc string, limit, n int) string {
	total := len(us160Lines(doc))
	if total <= limit {
		return ""
	}
	_, sections := us160Read(doc)
	sort.SliceStable(sections, func(i, j int) bool { return len(sections[i].lines) > len(sections[j].lines) })
	var named []string
	for _, s := range sections[:min(n, len(sections))] {
		named = append(named, fmt.Sprintf("%q (%d lines)", s.heading, len(s.lines)))
	}
	return fmt.Sprintf("CODEMAP.md is %d lines, over the %d this project allows; the longest sections are %s",
		total, limit, strings.Join(named, ", "))
}

func us160Doc(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(us160Map)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// us160Cells splits a table row into its trimmed cells.
func us160Cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	cells := strings.Split(row, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func us160IsSeparator(cells []string) bool {
	for _, c := range cells {
		if strings.Trim(c, ":-") != "" || !strings.Contains(c, "-") {
			return false
		}
	}
	return len(cells) > 0
}

// us160Packages is every directory under cmd/ and internal/ that holds a Go
// file that is not a test, as a slash path from the root.
func us160Packages(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				dir, err := filepath.Rel(filepath.Join("..", ".."), filepath.Dir(path))
				if err != nil {
					return err
				}
				dir = filepath.ToSlash(dir)
				if len(found) == 0 || found[len(found)-1] != dir {
					found = append(found, dir)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(found)
	out := found[:0]
	for i, p := range found {
		if i == 0 || p != found[i-1] {
			out = append(out, p)
		}
	}
	if len(out) < 20 {
		t.Fatalf("found %d packages under cmd/ and internal/, which cannot be right: %v", len(out), out)
	}
	return out
}

// us160DocWords is the most words of a package doc comment in dir.
func us160DocWords(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("..", "..", filepath.FromSlash(dir)))
	if err != nil {
		t.Fatal(err)
	}
	best := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "..", filepath.FromSlash(dir), e.Name()), nil,
			parser.ParseComments|parser.PackageClauseOnly)
		if err != nil {
			t.Fatal(err)
		}
		if f.Doc != nil {
			best = max(best, len(strings.Fields(f.Doc.Text())))
		}
	}
	return best
}

// us160Table is the package table of the first section: its header row, its
// separator, its rows, and the lines of the section that are neither.
func us160Table(section us160Section) (rows [][]string, hasHeader, hasSeparator bool, prose int) {
	for _, line := range section.lines[1:] {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case !strings.HasPrefix(trimmed, "|"):
			prose++
		default:
			cells := us160Cells(trimmed)
			switch {
			case us160IsSeparator(cells):
				hasSeparator = hasHeader
			case !hasHeader:
				hasHeader = true
			default:
				rows = append(rows, cells)
			}
		}
	}
	return rows, hasHeader, hasSeparator, prose
}

// AC-1: the map opens with one table, a row for every package under cmd/ and
// internal/ with its path, one line and where to start, and nothing but that
// table and a line of introduction stands in its way.
func TestAC1TheMapOpensWithOneTableWithARowForEveryPackage(t *testing.T) {
	preamble, sections := us160Read(us160Doc(t))
	if len(preamble) > us160MaxPreamble {
		t.Errorf("AC-1 the map has %d lines before its first section, over %d: it opens with the table, not with an essay",
			len(preamble), us160MaxPreamble)
	}
	if len(sections) == 0 {
		t.Fatal("AC-1 the map has no section")
	}
	rows, hasHeader, hasSeparator, prose := us160Table(sections[0])
	if !hasHeader || !hasSeparator {
		t.Fatalf("AC-1 the map's first section, %q, holds no table (a header row, a separator and a row for each package): "+
			"the map opens with the package table", sections[0].heading)
	}
	if prose > us160MaxTableProse {
		t.Errorf("AC-1 the table's section holds %d lines that are not table rows, over %d: what a package does goes in its doc comment",
			prose, us160MaxTableProse)
	}

	rowFor := map[string]bool{}
	for _, cells := range rows {
		if len(cells) != 3 {
			t.Errorf("AC-1 a row of the package table has %d cells, want path, one line and where to start: %v", len(cells), cells)
			continue
		}
		path := strings.Trim(cells[0], "` ")
		if rowFor[path] {
			t.Errorf("AC-1 the package table has two rows for %q", path)
		}
		rowFor[path] = true
		if cells[1] == "" || cells[2] == "" {
			t.Errorf("AC-1 the row for %q has an empty cell: it gives a one line and where to start", path)
		}
		if len(cells[1]) > us160MaxRowCell || len(cells[2]) > us160MaxRowCell {
			t.Errorf("AC-1 the row for %q has a cell over %d characters: a row is one line, and behaviour goes in the doc comment",
				path, us160MaxRowCell)
		}
		if info, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(path))); err != nil || !info.IsDir() {
			t.Errorf("AC-1 the package table has a row for %q, which is not a directory of the repository", path)
		}
	}
	for _, pkg := range us160Packages(t) {
		if !rowFor[pkg] {
			t.Errorf("AC-1 the package table has no row for %s", pkg)
		}
		// What a section stops saying about how a package behaves is said by its
		// doc comment or cut; a package whose comment is not there takes its
		// behaviour out of the repository altogether.
		if n := us160DocWords(t, pkg); n < 5 {
			t.Errorf("AC-1 %s has a package doc comment of %d words, want one that says what the package is", pkg, n)
		}
	}
}

// AC-1: every section after the table is at most twelve lines, and a heading
// is held by one section, so that `sdlc codemap write` can name it.
func TestAC1EverySectionAfterTheTableIsAtMostTwelveLines(t *testing.T) {
	_, sections := us160Read(us160Doc(t))
	if len(sections) == 0 {
		t.Fatal("AC-1 the map has no section")
	}
	seen := map[string]bool{}
	for i, s := range sections {
		key := strings.ToLower(s.heading)
		if seen[key] {
			t.Errorf("AC-1 the map has the heading %q twice, so no one section can be replaced by it", s.heading)
		}
		seen[key] = true
		if i == 0 {
			continue
		}
		if len(s.lines) > us160MaxSection {
			t.Errorf("AC-1 the section %q is %d lines with its heading, over %d: say where the place is, and cut how it behaves",
				s.heading, len(s.lines), us160MaxSection)
		}
	}
	if len(sections) == 1 {
		return
	}
	for _, s := range sections[1:] {
		if len(s.lines) < 2 {
			t.Errorf("AC-1 the section %q has a heading and nothing under it", s.heading)
		}
	}
}

// us160PathWord is a path inside a heading: two or more names between slashes.
// A bare file name is not one, since "Taskfile.yml `sandbox`" and
// "Taskfile.yml `hook-time`" are two places in one file.
var us160PathWord = regexp.MustCompile("[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+")

// us160Places is the places a heading is about: the paths it names, or, where
// it names none, the heading itself.
func us160Places(heading string) []string {
	var places []string
	for _, p := range us160PathWord.FindAllString(strings.ToLower(heading), -1) {
		places = append(places, strings.Trim(p, "./"))
	}
	if len(places) == 0 {
		places = []string{strings.ToLower(strings.TrimSpace(heading))}
	}
	return places
}

// AC-1 reads "at most one section of at most twelve lines for a place whose
// location cannot be guessed" as one section for each such place, the plural
// of the story's "the few places a reader cannot guess": a place that is held
// by two sections, by the same path or the same heading, is one place told
// twice, and says its location twice over.
func TestAC1NoPlaceAfterTheTableHasMoreThanOneSection(t *testing.T) {
	_, sections := us160Read(us160Doc(t))
	if len(sections) < 2 {
		t.Fatalf("AC-1 the map has %d sections, so it holds none after the package table", len(sections))
	}
	if _, hasHeader, hasSeparator, _ := us160Table(sections[0]); !hasHeader || !hasSeparator {
		t.Fatalf("AC-1 the map's first section, %q, is not the package table, so what follows it is not what the criterion limits", sections[0].heading)
	}
	held := map[string]string{}
	for _, s := range sections[1:] {
		for _, place := range us160Places(s.heading) {
			if first, ok := held[place]; ok && first != s.heading {
				t.Errorf("AC-1 the sections %q and %q are both about %q: a place has one section", first, s.heading, place)
				continue
			}
			held[place] = s.heading
		}
	}
}

// AC-5: a map past the project's line count fails a test that names the longest
// sections. The report is first held against a map built here, so that a
// failure on the real file says what the real file needs to hear.
func TestAC5TheMapFailsWhenItPassesTheLineCapNamingTheLongestSections(t *testing.T) {
	built := "# CODEMAP\n\n## a\n\n1\n2\n3\n\n## b\n\n1\n2\n3\n4\n5\n6\n\n## c\n\n1\n\n## d\n\n1\n2\n3\n4\n"
	if got := us160Report(built, 30, 3); got != "" {
		t.Fatalf("a map of %d lines is within 30 and the report says %q", len(us160Lines(built)), got)
	}
	got := us160Report(built, 10, 2)
	b, d, c := strings.Index(got, `"b"`), strings.Index(got, `"d"`), strings.Index(got, `"c"`)
	if b < 0 || d < 0 || b > d || c >= 0 {
		t.Fatalf("the report for a map over the cap does not name its two longest sections, longest first: %q", got)
	}

	doc := us160Doc(t)
	total := len(us160Lines(doc))
	if total > us160MaxLines {
		t.Errorf("AC-5 %s", us160Report(doc, us160MaxLines, 5))
	}
}

// AC-2: a bookkeeper's sections go into the map as it now is. The table is
// replaced whole, which is how a package is added to it; a section is added at
// the end; and every other section of the real map can be replaced without
// `sdlc codemap write`'s parse or Apply refusing it, which is what happens to a
// section with an underlined heading or an open comment.
func TestAC2ASectionOfTheNewShapeCanBeReplacedOrAdded(t *testing.T) {
	doc := us160Doc(t)
	trunk := []byte(doc)
	_, sections := us160Read(doc)
	if len(sections) == 0 {
		t.Fatal("AC-2 the map has no section")
	}
	_, hasHeader, hasSeparator, _ := us160Table(sections[0])
	if !hasHeader || !hasSeparator {
		t.Fatalf("AC-2 the map's first section, %q, is not a package table, so there is no table to replace", sections[0].heading)
	}

	apply := func(set string) ([]byte, error) {
		parsed, err := Parse([]byte(set))
		if err != nil {
			return nil, fmt.Errorf("parse: %w", err)
		}
		return Apply(trunk, trunk, parsed, false)
	}
	bodyOf := func(s us160Section) string { return strings.Join(s.lines[1:], "\n") }

	row := "| `internal/refund` | Works out what a customer is owed | `refund.go` |"
	set := ReplaceLine + "\n## " + sections[0].heading + "\n\n" + strings.TrimSpace(bodyOf(sections[0])) + "\n" + row + "\n"
	out, err := apply(set)
	if err != nil {
		t.Fatalf("AC-2 replacing the package table with a row added is refused: %v", err)
	}
	if got, ok := SectionText(out, sections[0].heading); !ok || !strings.Contains(got, row) {
		t.Errorf("AC-2 the replaced table does not hold the new row:\n%s", got)
	}
	for _, s := range sections[1:] {
		if got, ok := SectionText(out, s.heading); !ok || got != strings.TrimRight(strings.Join(s.lines, "\n"), "\n \t\r") {
			t.Errorf("AC-2 replacing the table changed the section %q", s.heading)
		}
	}

	add := "## internal/refund/refund.go\n\nPackage `refund` is where an invoice is credited.\n"
	out, err = apply(AddLine + "\n" + add)
	if err != nil {
		t.Fatalf("AC-2 adding a section to the map is refused: %v", err)
	}
	if !strings.HasSuffix(string(out), add) || len(us160Lines(string(out))) <= len(us160Lines(doc)) {
		t.Errorf("AC-2 an added section is not at the end of the map")
	}

	for _, s := range sections {
		line := "Also touches the refund path."
		set := ReplaceLine + "\n## " + s.heading + "\n\n" + strings.TrimSpace(bodyOf(s)) + "\n" + line + "\n"
		out, err := apply(set)
		if err != nil {
			t.Errorf("AC-2 replacing the section %q is refused: %v", s.heading, err)
			continue
		}
		if got, ok := SectionText(out, s.heading); !ok || !strings.HasSuffix(got, line) {
			t.Errorf("AC-2 the replaced section %q does not end with the line sent", s.heading)
		}
	}
}
