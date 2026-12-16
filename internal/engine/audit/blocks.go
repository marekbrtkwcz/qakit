package audit

import (
	"regexp"
	"strings"
	"time"
)

// Block-level "anti-slop" rules. The per-line rules in audit.go are easy to
// dodge by splitting a construct across lines; these rules look at whole
// test bodies and catch blocks using a lightweight brace/indent scanner over
// the masked code view (comments and string literals are blanked, so braces
// inside strings never confuse the matcher).

const (
	// RuleAssertionFreeTest flags a test whose body contains no assertion at
	// all (no expect/assert/t.Error/t.Fatal/pytest.raises/...).
	RuleAssertionFreeTest Rule = "assertion-free-test"
	// RuleWeakOnlyAssert flags a test whose every assertion is weak
	// (toBeDefined()/toBeTruthy()/toBeNull(), assert x is not None, t.Fail()).
	RuleWeakOnlyAssert Rule = "weak-only-assert"
	// RuleSwallowedError flags a multi-line catch/except whose body only
	// returns/continues/breaks, silently discarding the error.
	RuleSwallowedError Rule = "swallowed-error"
)

var (
	jsTestHeaderRe = regexp.MustCompile(`\b(?:test|it)\s*\(`)
	jsBodyOpenRe   = regexp.MustCompile(`(?:=>|function\s*\([^)]*\))\s*\{`)
	jsAssertCallRe = regexp.MustCompile(`\bexpect\s*\(|\bassert[\w.]*\s*\(`)
	jsWeakAssertRe = regexp.MustCompile(`\.(?:toBeDefined|toBeTruthy|toBeNull)\s*\(|\bassert\s*\(`)
	jsCatchRe      = regexp.MustCompile(`\bcatch\b`)
	jsReturnOnlyRe = regexp.MustCompile(`^(?:return\b[^;]*;?|;)*$`)
	goTestFuncRe   = regexp.MustCompile(`^\s*func\s+((?:Test|Benchmark|Fuzz)\w*)\s*\(\s*(\w+)\s+\*testing\.(?:T|B|F)\s*\)\s*\{`)
	goStrongAssert = regexp.MustCompile(`\.\s*(?:Error|Fatal|Errorf|Fatalf)\s*\(|\bassert[\w.]*\s*\(`)
	goHelperExitRe = regexp.MustCompile(`\bos\.Exit\s*\(`)
	goWeakAssertRe = regexp.MustCompile(`\.\s*(?:Fail|FailNow)\s*\(`)
	pyAssertRe     = regexp.MustCompile(`\bassert\b|\bassert\w+\s*\(|\bexpect\s*\(|self\.assert\w+\s*\(|pytest\.raises`)
	// Weak = bare truthiness (`assert x`) or `assert x is not None`. Calls
	// like `assert is_valid(x)` / `assert user.is_active()` are strong.
	pyWeakAssertRe  = regexp.MustCompile(`^\s*assert\s+.+?\s+is\s+not\s+None\s*$|^\s*assert\s+[\w.\[\]]+\s*$`)
	pySwallowOnlyRe = regexp.MustCompile(`^\s*(?:return\b[^#]*|continue\b|break\b|pass\b|\.\.\.)\s*$`)
	javaTestAttrRe  = regexp.MustCompile(`^\s*@(?:Test|ParameterizedTest|RepeatedTest)\b`)
	javaStrongRe    = regexp.MustCompile(`\b(?:assertEquals|assertNotEquals|assertTrue|assertFalse|assertThrows|assertDoesNotThrow|assertArrayEquals|assertIterableEquals|assertSame|assertNotSame|assertAll|assertThat|fail)\s*\(|\bAssertions\.(?:assertEquals|assertNotEquals|assertTrue|assertFalse|assertThrows|assertAll|fail)\s*\(|\bverify\s*\(|\.\s*(?:statusCode|body|header|contentType)\s*\(`)
	javaWeakRe      = regexp.MustCompile(`\b(?:Assertions\.)?assert(?:Not)?Null\s*\(`)
	csTestAttrRe    = regexp.MustCompile(`^\s*\[\s*(?:Fact|Theory|Test|TestCase)\b`)
	csStrongRe      = regexp.MustCompile(`\bAssert\.(?:Equal|NotEqual|True|False|Throws|ThrowsAsync|Contains|DoesNotContain|Empty|NotEmpty|Single|InRange|Matches|Same|NotSame|StrictEqual|That|Fail)\s*(?:<[^>]+>)?\s*\(|\b(?:Assertions\.)?Expect\s*\(|\.\s*Should\s*\(`)
	csWeakRe        = regexp.MustCompile(`\bAssert\.(?:Not)?Null\s*\(`)
)

// blockSpan is a 0-based inclusive line range of a test body.
type blockSpan struct{ start, end int }

func inSpan(spans []blockSpan, line int) bool {
	for _, s := range spans {
		if line >= s.start && line <= s.end {
			return true
		}
	}
	return false
}

// blockEmitter attaches adjacent waivers to block findings exactly like the
// per-line scanner does.
type blockEmitter struct {
	lines, noCommentLines []string
	lang                  sourceLang
	today                 time.Time
	findings              []Finding
	waivers               []Finding
	optIns                []Finding
}

func (e *blockEmitter) emit(relSlash string, lineIdx int, rule Rule, snippet string) {
	w, found := findAdjacentWaiver(e.lines, e.noCommentLines, lineIdx, e.lang)
	f := Finding{
		Path:    relSlash,
		Line:    lineIdx + 1,
		Rule:    rule,
		Snippet: truncateSnippet(strings.TrimSpace(snippet), 120),
	}
	switch {
	case !found:
		f.Status = StatusUnwaived
		e.findings = append(e.findings, f)
	case w.OptIn:
		f.Waiver = w
		f.Status = evaluateOptIn(w, rule, e.noCommentLines)
		if f.Status == StatusOptIn {
			e.optIns = append(e.optIns, f)
		} else {
			e.findings = append(e.findings, f)
		}
	default:
		f.Waiver = w
		status := evaluateWaiver(w, e.today)
		f.Status = status
		if status == StatusWaived {
			e.waivers = append(e.waivers, f)
		} else {
			e.findings = append(e.findings, f)
		}
	}
}

// scanBlocks runs the block-level rules for one file. lang selects the
// scanner; the caller only invokes it for test files of that language.
func scanBlocks(relSlash string, lines, codeLines, noCommentLines []string, lang sourceLang, today time.Time) (findings, waivers, optIns []Finding) {
	em := &blockEmitter{lines: lines, noCommentLines: noCommentLines, lang: lang, today: today}
	code := strings.Join(codeLines, "\n")
	offsets := lineOffsets(codeLines)
	switch lang {
	case langJS:
		spans := em.scanJSTests(relSlash, code, offsets)
		em.scanJSCatches(relSlash, code, offsets, spans)
	case langGo:
		em.scanGoTests(relSlash, code, offsets)
	case langPython:
		spans := em.scanPyTests(relSlash, codeLines)
		em.scanPyExcepts(relSlash, codeLines, spans)
	case langJava:
		spans := em.scanAnnotatedBraceTests(relSlash, code, codeLines, offsets, javaTestAttrRe, javaSkipRule.re, javaStrongRe, javaWeakRe)
		em.scanJSCatches(relSlash, code, offsets, spans)
	case langCSharp:
		spans := em.scanAnnotatedBraceTests(relSlash, code, codeLines, offsets, csTestAttrRe, csharpSkipRule.re, csStrongRe, csWeakRe)
		em.scanJSCatches(relSlash, code, offsets, spans)
	}
	return em.findings, em.waivers, em.optIns
}

// lineOffsets returns the byte offset of each line start in the joined code.
func lineOffsets(codeLines []string) []int {
	off := make([]int, len(codeLines))
	pos := 0
	for i, l := range codeLines {
		off[i] = pos
		pos += len(l) + 1
	}
	return off
}

// lineOfOffset maps a byte offset in the joined code to a 0-based line index.
func lineOfOffset(offsets []int, pos int) int {
	line := 0
	for i, o := range offsets {
		if o > pos {
			break
		}
		line = i
	}
	return line
}

// matchDelim returns the index of the closing delimiter matching the opener
// at code[open] ('{' or '('), or -1. The code view has strings/comments
// masked, so delimiters inside them are invisible.
func matchDelim(code string, open int) int {
	pairs := map[byte]byte{'{': '}', '(': ')'}
	close := pairs[code[open]]
	depth := 0
	for i := open; i < len(code); i++ {
		switch code[i] {
		case code[open]:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// jsAssertions classifies a JS test body: none / weak-only / strong.
func jsAssertions(body string) (hasAssert, allWeak bool) {
	lines := strings.Split(body, "\n")
	n := 0
	weak := 0
	for _, l := range lines {
		if !jsAssertCallRe.MatchString(l) {
			continue
		}
		n++
		if jsWeakAssertRe.MatchString(l) {
			weak++
		}
	}
	return n > 0, n > 0 && weak == n
}

func (e *blockEmitter) scanJSTests(relSlash, code string, offsets []int) []blockSpan {
	var spans []blockSpan
	for i, cl := range strings.Split(code, "\n") {
		loc := jsTestHeaderRe.FindStringIndex(cl)
		if loc == nil {
			continue
		}
		// A skipped/focused test is already reported by skip-test.
		if jsSkipRule.re.MatchString(cl) || regexp.MustCompile(`[{,]\s*skip\s*:`).MatchString(cl) {
			continue
		}
		// The callback body must open inside the test(...) argument list.
		openParen := offsets[i] + loc[1] - 1
		closeParen := matchDelim(code, openParen)
		if closeParen < 0 {
			continue
		}
		args := code[openParen:closeParen]
		bodyLoc := jsBodyOpenRe.FindStringIndex(args)
		if bodyLoc == nil {
			continue
		}
		openBrace := openParen + bodyLoc[1] - 1
		closeBrace := matchDelim(code, openBrace)
		if closeBrace < 0 {
			continue
		}
		body := code[openBrace+1 : closeBrace]
		endLine := lineOfOffset(offsets, closeBrace)
		if strings.TrimSpace(body) == "" {
			// Single-line empty bodies are already empty-test; multi-line
			// empty bodies have no assertions either.
			if endLine == i {
				continue
			}
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
			continue
		}
		hasAssert, allWeak := jsAssertions(body)
		spans = append(spans, blockSpan{start: i, end: endLine})
		switch {
		case !hasAssert:
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
		case allWeak:
			e.emit(relSlash, i, RuleWeakOnlyAssert, e.lines[i])
		}
	}
	return spans
}

func (e *blockEmitter) scanJSCatches(relSlash, code string, offsets []int, spans []blockSpan) {
	for i, cl := range strings.Split(code, "\n") {
		if !jsCatchRe.MatchString(cl) || !inSpan(spans, i) {
			continue
		}
		catchPos := offsets[i] + strings.Index(cl, "catch")
		openBrace := strings.IndexByte(code[catchPos:], '{')
		// `catch` must be followed by its block soon (allows `catch (e) {`);
		// a distant `{` means this was e.g. a promise `.catch(() => ...)`.
		if openBrace < 0 || openBrace > 60 {
			continue
		}
		openBrace += catchPos
		closeBrace := matchDelim(code, openBrace)
		if closeBrace < 0 {
			continue
		}
		endLine := lineOfOffset(offsets, closeBrace)
		if endLine == i {
			continue // single-line catch {} is already reported per-line
		}
		body := strings.TrimSpace(code[openBrace+1 : closeBrace])
		switch {
		case body == "":
			e.emit(relSlash, i, RuleEmptyCatch, e.lines[i])
		case jsReturnOnlyRe.MatchString(body):
			e.emit(relSlash, i, RuleSwallowedError, e.lines[i])
		}
	}
}

func (e *blockEmitter) scanGoTests(relSlash, code string, offsets []int) {
	for i, cl := range strings.Split(code, "\n") {
		m := goTestFuncRe.FindStringSubmatch(cl)
		if m == nil {
			continue
		}
		// TestMain(m *testing.M) is a setup hook, not a test.
		if m[1] == "TestMain" {
			continue
		}
		openBrace := strings.LastIndexByte(cl, '{')
		if openBrace < 0 {
			continue
		}
		openBrace += offsets[i]
		closeBrace := matchDelim(code, openBrace)
		if closeBrace < 0 {
			continue
		}
		body := code[openBrace+1 : closeBrace]
		// Subprocess helper processes (TestXxxHelper calling os.Exit) are not
		// tests themselves.
		if goHelperExitRe.MatchString(body) {
			continue
		}
		// A test whose body only skips is already reported by skip-test.
		if goTestSkipRule.re.MatchString(body) && !goStrongAssert.MatchString(body) && !goWeakAssertRe.MatchString(body) {
			continue
		}
		// Assertions may be delegated to helpers: assertXxx(...) calls or
		// passing the *testing.T receiver into a helper foo(t, ...).
		delegated := regexp.MustCompile(`\b\w+\s*\(\s*` + regexp.QuoteMeta(m[2]) + `\s*[,)]`)
		strong := 0
		weak := 0
		for _, l := range strings.Split(body, "\n") {
			switch {
			case goStrongAssert.MatchString(l) || delegated.MatchString(l):
				strong++
			case goWeakAssertRe.MatchString(l):
				weak++
			}
		}
		switch {
		case strong == 0 && weak == 0:
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
		case strong == 0:
			e.emit(relSlash, i, RuleWeakOnlyAssert, e.lines[i])
		}
	}
}

func (e *blockEmitter) scanPyTests(relSlash string, codeLines []string) []blockSpan {
	var spans []blockSpan
	for i, cl := range codeLines {
		if !pyDefTestHeaderRe.MatchString(cl) {
			continue
		}
		// Skip-decorated tests are already reported by skip-test.
		if i > 0 && pySkipRule.re.MatchString(codeLines[i-1]) {
			continue
		}
		headerIndent := leadingSpaces(cl)
		body := pyBodyLines(codeLines, i, headerIndent)
		// A test whose body only skips is already reported by skip-test.
		if pySkipRule.re.MatchString(strings.Join(body, "\n")) && !pyAssertRe.MatchString(strings.Join(body, "\n")) {
			continue
		}
		end := i + len(body)
		for end < len(codeLines) && strings.TrimSpace(codeLines[end]) == "" {
			end++
		}
		spans = append(spans, blockSpan{start: i, end: end})
		if len(body) == 0 {
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
			continue
		}
		strong := 0
		weak := 0
		for _, l := range body {
			if !pyAssertRe.MatchString(l) {
				continue
			}
			if pyWeakAssertRe.MatchString(l) {
				weak++
			} else {
				strong++
			}
		}
		switch {
		case strong == 0 && weak == 0:
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
		case strong == 0:
			e.emit(relSlash, i, RuleWeakOnlyAssert, e.lines[i])
		}
	}
	return spans
}

func (e *blockEmitter) scanPyExcepts(relSlash string, codeLines []string, spans []blockSpan) {
	for i, cl := range codeLines {
		if !pyExceptHeaderRe.MatchString(cl) || !inSpan(spans, i) {
			continue
		}
		headerIndent := leadingSpaces(cl)
		body := pyBodyLines(codeLines, i, headerIndent)
		if len(body) == 0 {
			continue
		}
		allPass := true
		allSwallow := true
		for _, l := range body {
			if !pyPassOnlyRe.MatchString(l) {
				allPass = false
			}
			if !pySwallowOnlyRe.MatchString(l) {
				allSwallow = false
			}
		}
		// pass-only bodies are already reported as empty-catch by the
		// existing multiline scanner; only return/continue/break bodies are
		// new (swallowed-error).
		if allSwallow && !allPass {
			e.emit(relSlash, i, RuleSwallowedError, e.lines[i])
		}
	}
}

// scanAnnotatedBraceTests scans Java (@Test) and C# ([Fact]/[Theory]/[Test])
// test methods whose body opens with '{' on the signature line or a following
// line (Allman style in C#). Adjacent skip annotations prevent double-reporting
// alongside skip-test.
func (e *blockEmitter) scanAnnotatedBraceTests(relSlash, code string, codeLines []string, offsets []int, attrRe, skipRe, strongRe, weakRe *regexp.Regexp) []blockSpan {
	var spans []blockSpan
	for i := 0; i < len(codeLines); i++ {
		if !attrRe.MatchString(codeLines[i]) {
			continue
		}
		// Skip attribute on the same line (e.g. [Fact(Skip = "...")]).
		if skipRe.MatchString(codeLines[i]) {
			continue
		}
		// Check adjacent preceding annotations (e.g. @Disabled above @Test).
		skipped := false
		for back := i - 1; back >= 0 && back >= i-3; back-- {
			t := strings.TrimSpace(codeLines[back])
			if t == "" {
				continue
			}
			if skipRe.MatchString(codeLines[back]) {
				skipped = true
				break
			}
			if !strings.HasPrefix(t, "@") && !strings.HasPrefix(t, "[") {
				break
			}
		}
		if skipped {
			continue
		}
		// Scan forward up to 6 lines for the method opening '{' (skipping
		// sibling annotations like @DisplayName or [InlineData]).
		openBrace := -1
		for j := i + 1; j < len(codeLines) && j <= i+6; j++ {
			if skipRe.MatchString(codeLines[j]) {
				skipped = true
				break
			}
			if idx := strings.IndexByte(codeLines[j], '{'); idx >= 0 {
				openBrace = offsets[j] + idx
				break
			}
		}
		if skipped || openBrace < 0 {
			continue
		}
		closeBrace := matchDelim(code, openBrace)
		if closeBrace < 0 {
			continue
		}
		body := code[openBrace+1 : closeBrace]
		endLine := lineOfOffset(offsets, closeBrace)
		spans = append(spans, blockSpan{start: i, end: endLine})
		strong := 0
		weak := 0
		for _, l := range strings.Split(body, "\n") {
			switch {
			case strongRe.MatchString(l):
				strong++
			case weakRe.MatchString(l):
				weak++
			}
		}
		switch {
		case strong == 0 && weak == 0:
			e.emit(relSlash, i, RuleAssertionFreeTest, e.lines[i])
		case strong == 0:
			e.emit(relSlash, i, RuleWeakOnlyAssert, e.lines[i])
		}
		i = endLine
	}
	return spans
}

// pyBodyLines returns the non-blank body lines of the block opened at header
// line i (indentation-based scoping).
func pyBodyLines(codeLines []string, i, headerIndent int) []string {
	var body []string
	for j := i + 1; j < len(codeLines); j++ {
		l := codeLines[j]
		if strings.TrimSpace(l) == "" {
			continue
		}
		if leadingSpaces(l) <= headerIndent {
			break
		}
		body = append(body, l)
	}
	return body
}
