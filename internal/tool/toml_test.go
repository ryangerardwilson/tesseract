package tool

import "testing"

func TestSameValueComparesTheDecodedValue(t *testing.T) {
	for _, c := range []struct {
		raw, literal string
		same         bool
	}{
		{`["up", "k"]`, `["up", "k"]`, true},
		{"[\n  \"up\", # arrow\n  'k',\n]\n", `["up", "k"]`, true},
		{`["up k"]`, `["up", "k"]`, false},
		{`"true"`, `true`, false},
		{` "a" # note`, `"a"`, true},
	} {
		same, err := sameValue(c.raw, c.literal)
		if err != nil || same != c.same {
			t.Errorf("sameValue(%q, %q) = %v, %v; want %v", c.raw, c.literal, same, err, c.same)
		}
	}
}

func TestHeadersInsideStringsAreNotTables(t *testing.T) {
	doc, err := parseTOML("a = '''\n[ui]\n'''\nb = \"[ui]\"\n[ui]\ntheme = \"x\"\n")
	if err != nil {
		t.Fatal(err)
	}
	raw, ok, err := doc.lookup(tablePath("ui"), "theme")
	if err != nil || !ok || raw != " \"x\"\n" {
		t.Fatalf("lookup = %q, %v, %v", raw, ok, err)
	}
	if section, _ := doc.section(""); len(section.keys) != 2 {
		t.Fatalf("the root table holds %d keys, want 2", len(section.keys))
	}
}

func TestATableThatAppearsTwiceIsAnError(t *testing.T) {
	doc, err := parseTOML("[ui]\ntheme = \"a\"\n[ui]\ntheme = \"b\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.set(tablePath("ui"), "theme", `"c"`); err == nil {
		t.Fatal("set wrote into a table that appears twice")
	}
}
