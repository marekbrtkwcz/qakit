package audit

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type sourceLang int

const (
	langNone sourceLang = iota
	langJS
	langGo
	langPython
	langJava
	langCSharp
)

func langForFile(relSlash string) sourceLang {
	switch filepath.Ext(strings.ToLower(relSlash)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return langJS
	case ".go":
		return langGo
	case ".py":
		return langPython
	case ".java":
		return langJava
	case ".cs":
		return langCSharp
	default:
		return langNone
	}
}

// maskSource produces two line-aligned views of src:
//   - codeOnly: both comments and string-literal interiors replaced with spaces
//     (quotes and newlines preserved), used for matching executable skip calls
//     without false positives in string literals or trailing/block comments.
//   - noComments: only comments replaced with spaces (string literals preserved),
//     used by readsEnvName so `os.Getenv("FOO")` matches while `// FOO` does not.
func maskSource(src string, lang sourceLang) (codeOnly, noComments []string) {
	if lang == langNone {
		lines := splitLines([]byte(src))
		return lines, lines
	}
	codeBuf := []byte(src)
	noCommBuf := []byte(src)
	n := len(src)

	maskBoth := func(i int) {
		if src[i] != '\n' && src[i] != '\r' {
			codeBuf[i] = ' '
			noCommBuf[i] = ' '
		}
	}
	maskCode := func(i int) {
		if src[i] != '\n' && src[i] != '\r' {
			codeBuf[i] = ' '
		}
	}

	// scanJSTemplate masks the body of a JS template literal starting right
	// after the opening '`' or resuming right after a closing '}' of `${...}`.
	// Returns the new index and true if it paused at `${` to lex an expression.
	scanJSTemplate := func(pos int) (int, bool) {
		for pos < n {
			if src[pos] == '\\' && pos+1 < n {
				maskCode(pos)
				if src[pos+1] == '\r' && pos+2 < n && src[pos+2] == '\n' {
					pos += 3
				} else {
					maskCode(pos + 1)
					pos += 2
				}
				continue
			}
			if src[pos] == '$' && pos+1 < n && src[pos+1] == '{' {
				return pos + 2, true
			}
			if src[pos] == '`' {
				return pos + 1, false
			}
			maskCode(pos)
			pos++
		}
		return pos, false
	}

	canStartRegex := true
	var templateBraces []int

	i := 0
	for i < n {
		c := src[i]
		switch lang {
		case langJS, langGo, langJava, langCSharp:
			// Line comment: // ...
			if c == '/' && i+1 < n && src[i+1] == '/' {
				for i < n && src[i] != '\n' {
					maskBoth(i)
					i++
				}
				continue
			}
			// Block comment: /* ... */
			if c == '/' && i+1 < n && src[i+1] == '*' {
				maskBoth(i)
				maskBoth(i + 1)
				i += 2
				for i < n {
					if src[i] == '*' && i+1 < n && src[i+1] == '/' {
						maskBoth(i)
						maskBoth(i + 1)
						i += 2
						break
					}
					maskBoth(i)
					i++
				}
				continue
			}
			// JS regex literal: /pattern/flags (only in expression-start position).
			if lang == langJS && c == '/' && canStartRegex {
				i++
				inClass := false
				for i < n && src[i] != '\n' {
					if src[i] == '\\' && i+1 < n && src[i+1] != '\n' {
						maskCode(i)
						maskCode(i + 1)
						i += 2
						continue
					}
					if src[i] == '[' {
						inClass = true
					} else if src[i] == ']' {
						inClass = false
					} else if src[i] == '/' && !inClass {
						i++
						break
					}
					maskCode(i)
					i++
				}
				canStartRegex = false
				continue
			}
			// Quoted string / rune literal: "..." or '...'
			if c == '"' || c == '\'' {
				quote := c
				i++
				for i < n {
					if src[i] == '\\' && i+1 < n {
						maskCode(i)
						if src[i+1] == '\r' && i+2 < n && src[i+2] == '\n' {
							i += 3
						} else {
							maskCode(i + 1)
							i += 2
						}
						continue
					}
					if src[i] == quote {
						i++
						break
					}
					if src[i] == '\n' {
						break
					}
					maskCode(i)
					i++
				}
				canStartRegex = false
				continue
			}
			// Backtick raw/template literal: `...`
			if c == '`' {
				i++
				if lang == langJS {
					var enteredExpr bool
					i, enteredExpr = scanJSTemplate(i)
					if enteredExpr {
						templateBraces = append(templateBraces, 0)
						canStartRegex = true
					} else {
						canStartRegex = false
					}
					continue
				}
				for i < n {
					if src[i] == '`' {
						i++
						break
					}
					maskCode(i)
					i++
				}
				continue
			}
			// Track braces inside JS `${...}` template interpolations and update regex context.
			if lang == langJS {
				if c == '{' && len(templateBraces) > 0 {
					templateBraces[len(templateBraces)-1]++
					canStartRegex = true
					i++
					continue
				}
				if c == '}' && len(templateBraces) > 0 {
					top := len(templateBraces) - 1
					if templateBraces[top] > 0 {
						templateBraces[top]--
						canStartRegex = false
						i++
						continue
					}
					templateBraces = templateBraces[:top]
					var enteredExpr bool
					i, enteredExpr = scanJSTemplate(i + 1)
					if enteredExpr {
						templateBraces = append(templateBraces, 0)
						canStartRegex = true
					} else {
						canStartRegex = false
					}
					continue
				}
				if isIdentStart(c) {
					start := i
					for i < n && isIdentPart(src[i]) {
						i++
					}
					canStartRegex = isRegexPrefixKeyword(src[start:i])
					continue
				}
				if c >= '0' && c <= '9' {
					for i < n && (isIdentPart(src[i]) || src[i] == '.') {
						i++
					}
					canStartRegex = false
					continue
				}
				if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
					canStartRegex = isRegexPrefixPunct(c)
				}
			}
			i++

		case langPython:
			// Line comment: # ...
			if c == '#' {
				for i < n && src[i] != '\n' {
					maskBoth(i)
					i++
				}
				continue
			}
			// Triple-quoted string: """...""" or '''...'''
			if (c == '"' || c == '\'') && i+2 < n && src[i+1] == c && src[i+2] == c {
				quote := c
				i += 3
				for i < n {
					if src[i] == '\\' && i+1 < n {
						maskCode(i)
						if src[i+1] == '\r' && i+2 < n && src[i+2] == '\n' {
							i += 3
						} else {
							maskCode(i + 1)
							i += 2
						}
						continue
					}
					if src[i] == quote && i+2 < n && src[i+1] == quote && src[i+2] == quote {
						i += 3
						break
					}
					maskCode(i)
					i++
				}
				continue
			}
			// Single-line string: "..." or '...'
			if c == '"' || c == '\'' {
				quote := c
				i++
				for i < n {
					if src[i] == '\\' && i+1 < n {
						maskCode(i)
						if src[i+1] == '\r' && i+2 < n && src[i+2] == '\n' {
							i += 3
						} else {
							maskCode(i + 1)
							i += 2
						}
						continue
					}
					if src[i] == quote {
						i++
						break
					}
					if src[i] == '\n' {
						break
					}
					maskCode(i)
					i++
				}
				continue
			}
			i++
		}
	}

	return splitLines(codeBuf), splitLines(noCommBuf)
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isRegexPrefixKeyword(word string) bool {
	switch word {
	case "return", "throw", "case", "in", "of", "typeof", "void", "delete", "new", "yield", "await", "else", "do":
		return true
	}
	return false
}

func isRegexPrefixPunct(c byte) bool {
	switch c {
	case '(', '[', '{', ',', ';', ':', '=', '!', '?', '&', '|', '^', '~', '+', '-', '*', '%', '<', '>':
		return true
	}
	return false
}

// decodeText converts UTF-16 (LE/BE) and UTF-32 (LE/BE) BOM-prefixed files
// into UTF-8 so regex rules match them instead of silently producing 0 hits.
// Plain UTF-8 (with or without BOM) is returned with any UTF-8 BOM stripped.
func decodeText(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0xFE && data[3] == 0xFF {
		return decodeUTF32(data[4:], binary.BigEndian)
	}
	if len(data) >= 4 && data[0] == 0xFF && data[1] == 0xFE && data[2] == 0x00 && data[3] == 0x00 {
		return decodeUTF32(data[4:], binary.LittleEndian)
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], binary.LittleEndian)
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], binary.BigEndian)
	}
	return data
}

func decodeUTF16(data []byte, order binary.ByteOrder) []byte {
	n := len(data) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = order.Uint16(data[2*i : 2*i+2])
	}
	runes := utf16.Decode(u16)
	var buf bytes.Buffer
	buf.Grow(len(runes))
	for _, r := range runes {
		buf.WriteRune(r)
	}
	return buf.Bytes()
}

func decodeUTF32(data []byte, order binary.ByteOrder) []byte {
	n := len(data) / 4
	var buf bytes.Buffer
	buf.Grow(n)
	for i := 0; i < n; i++ {
		r := rune(order.Uint32(data[4*i : 4*i+4]))
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		buf.WriteRune(r)
	}
	return buf.Bytes()
}

func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	raw := strings.Split(string(data), "\n")
	// Drop a single trailing empty element produced by a final newline,
	// matching bufio.Scanner line semantics without any 1 MB line-length cap.
	if len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	for i, line := range raw {
		raw[i] = strings.TrimSuffix(line, "\r")
	}
	return raw
}
