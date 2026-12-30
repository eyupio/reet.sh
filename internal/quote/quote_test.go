package quote

import "testing"

func TestQuoting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		quote func(string) string
		in    string
		want  string
	}{
		{"shell, plain", Shell, "/a b", `'/a b'`},
		{"shell, empty", Shell, "", `''`},
		{"shell, a quote and an expansion", Shell, `it's $(id)`, `'it'\''s $(id)'`},
		{"systemd, specifier and variable", Systemd, `/50%/$HOME`, `"/50%%/$$HOME"`},
		{"systemd, quote and newline", Systemd, "a\"\nb", `"a\"\nb"`},
		{"xml", XML, `<a b="c">&'`, `&lt;a b=&quot;c&quot;&gt;&amp;&apos;`},
	} {
		if got := tc.quote(tc.in); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}
