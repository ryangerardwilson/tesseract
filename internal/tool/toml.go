package tool

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// tomlDoc is a TOML file split into lines, with each table header and each
// key located. Only the structure is scanned. A value is decoded only when an
// owned key asks for it, so no other value leaves the file.
type tomlDoc struct {
	lines    []string
	sections []tomlSection
}

// tomlSection is one table: the root table before the first header, or a
// [header] and the lines up to the next header.
type tomlSection struct {
	path   string
	header int
	keys   []tomlKey
}

// tomlKey is one key = value, on lines first through last. value is the
// line offset just past the =, on the first line.
type tomlKey struct {
	name  string
	first int
	last  int
	value int
}

// tomlScan carries the string and bracket state from one line to the next.
type tomlScan struct {
	multi string
	depth int
}

func parseTOML(text string) (*tomlDoc, error) {
	doc := &tomlDoc{lines: strings.SplitAfter(text, "\n")}
	if n := len(doc.lines); n > 0 && doc.lines[n-1] == "" {
		doc.lines = doc.lines[:n-1]
	}
	doc.sections = []tomlSection{{header: -1}}
	var scan tomlScan
	for i, line := range doc.lines {
		if scan.multi != "" || scan.depth > 0 {
			scan.line(line, 0)
			doc.current().keys[len(doc.current().keys)-1].last = i
			continue
		}
		if err := doc.structural(i, line, &scan); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	if scan.multi != "" || scan.depth > 0 {
		return nil, fmt.Errorf("unterminated value at end of file")
	}
	return doc, nil
}

func (d *tomlDoc) current() *tomlSection {
	return &d.sections[len(d.sections)-1]
}

// structural reads a line that starts outside any value: blank, a comment, a
// header, or the start of a key.
func (d *tomlDoc) structural(i int, line string, scan *tomlScan) error {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || trimmed[0] == '#' {
		return nil
	}
	if trimmed[0] == '[' {
		path, err := headerPath(trimmed)
		if err != nil {
			return err
		}
		d.sections = append(d.sections, tomlSection{path: path, header: i})
		return nil
	}
	eq := keyEnd(line)
	if eq < 0 {
		return fmt.Errorf("expected key = value")
	}
	name, err := keyPath(line[:eq])
	if err != nil {
		return err
	}
	scan.line(line, eq+1)
	section := d.current()
	section.keys = append(section.keys, tomlKey{name: name, first: i, last: i, value: eq + 1})
	return nil
}

// line advances the scan state over line from offset start and returns the
// offset of a comment that starts outside a string, or -1.
func (s *tomlScan) line(line string, start int) int {
	for i := start; i < len(line); i++ {
		if s.multi != "" {
			if strings.HasPrefix(line[i:], s.multi) {
				i += 2
				for i+1 < len(line) && line[i+1] == s.multi[0] {
					i++
				}
				s.multi = ""
			} else if s.multi == `"""` && line[i] == '\\' {
				i++
			}
			continue
		}
		switch c := line[i]; {
		case c == '#':
			return i
		case strings.HasPrefix(line[i:], `"""`), strings.HasPrefix(line[i:], `'''`):
			s.multi = line[i : i+3]
			i += 2
		case c == '"' || c == '\'':
			i = stringEnd(line, i)
		case c == '[' || c == '{':
			s.depth++
		case c == ']' || c == '}':
			s.depth--
		}
	}
	return -1
}

// stringEnd is the offset of the quote that closes the one-line string
// opened at i, or the end of the line.
func stringEnd(line string, i int) int {
	quote := line[i]
	for j := i + 1; j < len(line); j++ {
		if quote == '"' && line[j] == '\\' {
			j++
			continue
		}
		if line[j] == quote {
			return j
		}
	}
	return len(line)
}

// keyEnd is the offset of the = after a key, outside quotes, or -1.
func keyEnd(line string) int {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"', '\'':
			i = stringEnd(line, i)
		case '=':
			return i
		}
	}
	return -1
}

// headerPath is the dotted path of a [table] header. An [[array]] header
// gets a path no owned table can match.
func headerPath(trimmed string) (string, error) {
	array := strings.HasPrefix(trimmed, "[[")
	inner := trimmed[1:]
	if array {
		inner = trimmed[2:]
	}
	end := -1
	for i := 0; i < len(inner); i++ {
		if inner[i] == '"' || inner[i] == '\'' {
			i = stringEnd(inner, i)
			continue
		}
		if inner[i] == ']' {
			end = i
			break
		}
	}
	if end < 0 {
		return "", fmt.Errorf("unclosed table header")
	}
	path, err := keyPath(inner[:end])
	if array {
		path = "[[" + path
	}
	return path, err
}

// keyPath joins the parts of a dotted key with a unit separator, with quoted
// parts unquoted, so "ui" and ui match.
func keyPath(text string) (string, error) {
	var parts []string
	rest := strings.TrimSpace(text)
	for {
		part, tail, err := keyPart(rest)
		if err != nil {
			return "", err
		}
		parts = append(parts, part)
		tail = strings.TrimSpace(tail)
		if tail == "" {
			return strings.Join(parts, "\x1f"), nil
		}
		if tail[0] != '.' {
			return "", fmt.Errorf("malformed key")
		}
		rest = strings.TrimSpace(tail[1:])
	}
}

func keyPart(text string) (string, string, error) {
	if text == "" {
		return "", "", fmt.Errorf("empty key")
	}
	if text[0] == '"' || text[0] == '\'' {
		end := stringEnd(text, 0)
		if end >= len(text) {
			return "", "", fmt.Errorf("unclosed quoted key")
		}
		part, err := decodeString(text[:end+1])
		return part, text[end+1:], err
	}
	end := strings.IndexAny(text, ". \t")
	if end < 0 {
		end = len(text)
	}
	if !isBareKey(text[:end]) {
		return "", "", fmt.Errorf("malformed key")
	}
	return text[:end], text[end:], nil
}

func isBareKey(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func tablePath(parts ...string) string {
	return strings.Join(parts, "\x1f")
}

func (d *tomlDoc) section(path string) (*tomlSection, error) {
	var found *tomlSection
	for i := range d.sections {
		if d.sections[i].path != path || (path == "" && d.sections[i].header >= 0) {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("table [%s] appears twice", displayPath(path))
		}
		found = &d.sections[i]
	}
	return found, nil
}

func (s *tomlSection) key(name string) *tomlKey {
	for i := range s.keys {
		if s.keys[i].name == name {
			return &s.keys[i]
		}
	}
	return nil
}

func displayPath(path string) string {
	return strings.ReplaceAll(path, "\x1f", ".")
}

// rawValue is the text after the = of key, through its last line.
func (d *tomlDoc) rawValue(key *tomlKey) string {
	text := d.lines[key.first][key.value:]
	for i := key.first + 1; i <= key.last; i++ {
		text += d.lines[i]
	}
	return text
}

// lookup returns the raw value of an owned key, and whether it is there.
func (d *tomlDoc) lookup(table, name string) (string, bool, error) {
	section, err := d.section(table)
	if err != nil || section == nil {
		return "", false, err
	}
	key := section.key(name)
	if key == nil {
		return "", false, nil
	}
	return d.rawValue(key), true, nil
}

// set writes key = literal in table. An existing key keeps its lines' place
// and a comment on its line.
// A missing key goes after the table's last key, and a missing table goes at
// the end of the file.
func (d *tomlDoc) set(table, name, literal string) error {
	section, err := d.section(table)
	if err != nil {
		return err
	}
	line := renderKey(name) + " = " + literal + "\n"
	if section == nil {
		d.appendTable(table, []string{line})
		return nil
	}
	key := section.key(name)
	if key == nil {
		d.insert(d.afterKeys(section), []string{line})
		return nil
	}
	if same, err := sameValue(d.rawValue(key), literal); err != nil {
		return fmt.Errorf("[%s] %s: %w", displayPath(table), name, err)
	} else if same {
		return nil
	}
	first := d.lines[key.first]
	indent := first[:len(first)-len(strings.TrimLeft(first, " \t"))]
	if key.first == key.last {
		var scan tomlScan
		if at := scan.line(first, key.value); at >= 0 {
			line = strings.TrimSuffix(line, "\n") + " " + strings.TrimRight(first[at:], "\r\n") + "\n"
		}
	}
	d.splice(key.first, key.last+1, []string{indent + line})
	return nil
}

// tableKey is one key line replaceTable writes.
type tableKey struct {
	name    string
	literal string
}

// replaceTable sets the keys of an owned table to keys. A table that already
// holds those keys and values keeps its bytes. Comments and blank lines after
// its last key stay. A missing table is added only when keys is not empty.
func (d *tomlDoc) replaceTable(table string, keys []tableKey) error {
	section, err := d.section(table)
	if err != nil {
		return err
	}
	lines := make([]string, len(keys))
	for i, key := range keys {
		lines[i] = renderKey(key.name) + " = " + key.literal + "\n"
	}
	if section == nil {
		if len(lines) > 0 {
			d.appendTable(table, lines)
		}
		return nil
	}
	if same, err := d.holds(section, keys); err != nil || same {
		return err
	}
	start := section.header + 1
	end := d.afterKeys(section)
	d.insert(end, nil)
	d.splice(start, end, lines)
	return nil
}

// holds reports whether a table's keys are exactly keys, in order.
func (d *tomlDoc) holds(section *tomlSection, keys []tableKey) (bool, error) {
	if len(section.keys) != len(keys) {
		return false, nil
	}
	for i, key := range keys {
		if section.keys[i].name != key.name {
			return false, nil
		}
		same, err := sameValue(d.rawValue(&section.keys[i]), key.literal)
		if err != nil {
			return false, fmt.Errorf("[%s] %s: %w", displayPath(section.path), key.name, err)
		}
		if !same {
			return false, nil
		}
	}
	return true, nil
}

func (d *tomlDoc) afterKeys(section *tomlSection) int {
	if n := len(section.keys); n > 0 {
		return section.keys[n-1].last + 1
	}
	return section.header + 1
}

func (d *tomlDoc) appendTable(table string, lines []string) {
	if n := len(d.lines); n > 0 && !strings.HasSuffix(d.lines[n-1], "\n") {
		d.lines[n-1] += "\n"
	}
	block := []string{"[" + renderTablePath(table) + "]\n"}
	if len(d.lines) > 0 {
		block = append([]string{"\n"}, block...)
	}
	d.lines = append(d.lines, append(block, lines...)...)
	d.reparse()
}

func (d *tomlDoc) insert(at int, lines []string) {
	if at > 0 && !strings.HasSuffix(d.lines[at-1], "\n") {
		d.lines[at-1] += "\n"
	}
	d.splice(at, at, lines)
}

func (d *tomlDoc) splice(start, end int, lines []string) {
	out := append([]string{}, d.lines[:start]...)
	out = append(out, lines...)
	d.lines = append(out, d.lines[end:]...)
	d.reparse()
}

// reparse locates keys again after an edit. The text was valid before the
// edit and the edit wrote only rendered lines, so it cannot fail.
func (d *tomlDoc) reparse() {
	if again, err := parseTOML(d.String()); err == nil {
		*d = *again
	}
}

func (d *tomlDoc) String() string {
	return strings.Join(d.lines, "")
}

func renderTablePath(path string) string {
	parts := strings.Split(path, "\x1f")
	for i, part := range parts {
		parts[i] = renderKey(part)
	}
	return strings.Join(parts, ".")
}

func renderKey(name string) string {
	if isBareKey(name) {
		return name
	}
	return tomlString(name)
}

// sameValue reports whether the raw value already holds literal, so a key
// that is already right keeps its bytes.
func sameValue(raw, literal string) (bool, error) {
	have, err := parseValue(raw)
	if err != nil {
		return false, err
	}
	want, err := parseValue(literal)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(have, want), nil
}

// parseValue decodes the owned value shapes: a string, a bool, or an array
// of strings. Comments and whitespace around it are skipped.
func parseValue(raw string) (any, error) {
	p := &valueParser{text: raw}
	p.space()
	value, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.pos < len(p.text) {
		return nil, fmt.Errorf("unexpected text after the value")
	}
	return value, nil
}

type valueParser struct {
	text string
	pos  int
}

// space skips whitespace, newlines, and comments.
func (p *valueParser) space() {
	for p.pos < len(p.text) {
		switch p.text[p.pos] {
		case ' ', '\t', '\r', '\n':
			p.pos++
		case '#':
			for p.pos < len(p.text) && p.text[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *valueParser) value() (any, error) {
	rest := p.text[p.pos:]
	switch {
	case strings.HasPrefix(rest, "true"):
		p.pos += 4
		return true, nil
	case strings.HasPrefix(rest, "false"):
		p.pos += 5
		return false, nil
	case strings.HasPrefix(rest, "["):
		return p.array()
	case strings.HasPrefix(rest, `"`), strings.HasPrefix(rest, "'"):
		return p.str()
	}
	return nil, fmt.Errorf("expected a string, a bool, or an array of strings")
}

func (p *valueParser) str() (string, error) {
	rest := p.text[p.pos:]
	if strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''") {
		return "", fmt.Errorf("multi-line strings are not supported for owned keys")
	}
	end := stringEnd(rest, 0)
	if end >= len(rest) {
		return "", fmt.Errorf("unclosed string")
	}
	p.pos += end + 1
	return decodeString(rest[:end+1])
}

func (p *valueParser) array() ([]string, error) {
	p.pos++
	out := []string{}
	for {
		p.space()
		if p.pos >= len(p.text) {
			return nil, fmt.Errorf("unclosed array")
		}
		if p.text[p.pos] == ']' {
			p.pos++
			return out, nil
		}
		item, err := p.str()
		if err != nil {
			return nil, err
		}
		out = append(out, item)
		p.space()
		if p.pos < len(p.text) && p.text[p.pos] == ',' {
			p.pos++
		}
	}
}

// decodeString decodes a one-line basic or literal TOML string, quotes
// included.
func decodeString(quoted string) (string, error) {
	if quoted[0] == '\'' {
		return quoted[1 : len(quoted)-1], nil
	}
	value, err := strconv.Unquote(quoted)
	if err != nil {
		return "", fmt.Errorf("malformed string")
	}
	return value, nil
}

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || r == utf8.RuneError:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func tomlBool(on bool) string {
	return strconv.FormatBool(on)
}

func tomlStrings(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = tomlString(item)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
