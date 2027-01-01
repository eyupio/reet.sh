package vmegress

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func randomOf(alphabet string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))]
	}
	return string(b)
}

func prefixOf(s string) string { return fakePrefix(s) }

func TestAFakeKeepsThePrefixLengthAndAlphabet(t *testing.T) {
	cases := map[string]struct{ real, alphabet string }{
		"anthropic": {"sk-ant-usr-" + randomOf(base64url, 95), base64url},
		"github":    {"gho_" + randomOf(alnum, 36), alnum},
		"pat":       {"github_pat_" + randomOf(alnum+"_", 82), base64url},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Fake(c.real)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(c.real) {
				t.Fatalf("length %d, want %d", len(got), len(c.real))
			}
			prefix := prefixOf(c.real)
			if !strings.HasPrefix(got, prefix) {
				t.Fatalf("%q does not keep the prefix %q", got, prefix)
			}
			for _, r := range got[len(prefix):] {
				if !strings.ContainsRune(c.alphabet, r) {
					t.Fatalf("%q is outside the alphabet", r)
				}
			}
			if got == c.real {
				t.Fatal("the fake equals the real value")
			}
		})
	}
}

func TestTwoFakesOfOneKeyDiffer(t *testing.T) {
	real := "gho_" + randomOf(alnum, 36)
	seen := map[string]bool{}
	for range 1000 {
		got, err := Fake(real)
		if err != nil {
			t.Fatal(err)
		}
		if seen[got] {
			t.Fatal("two fakes were equal")
		}
		seen[got] = true
	}
}

func TestAFakeNeverCopiesEightBytesOfTheRealValue(t *testing.T) {
	real := "gho_" + randomOf(alnum, 36)
	for range 1000 {
		got, err := Fake(real)
		if err != nil {
			t.Fatal(err)
		}
		rest := got[len(prefixOf(real)):]
		for i := 0; i+8 <= len(rest); i++ {
			if strings.Contains(real, rest[i:i+8]) {
				t.Fatalf("%q copies eight bytes of the real value", got)
			}
		}
	}
}

func TestAValueTooShortForSixtyFourBitsIsRefused(t *testing.T) {
	_, err := Fake("gho_abc")
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), "abc") {
		t.Fatalf("the error leaks the value: %v", err)
	}
}

// The kept prefix is the vendor's tag: words of letters, each maybe ending in digits, and their separators. A word
// that looks random ends it, so none of the key's random part is ever kept.
func TestAFakeKeepsOnlyTheVendorsTag(t *testing.T) {
	tail := randomOf(alnum, 60)
	for real, want := range map[string]string{
		"sk-ant-api03-" + tail:       "sk-ant-api03-",
		"sk-ant-usr-" + tail:         "sk-ant-usr-",
		"ghp_" + tail:                "ghp_",
		"github_pat_11" + tail:       "github_pat_",
		"sk-ant-api03-Ab-" + tail:    "sk-ant-api03-",
		"x7Kq9_" + tail:              "",
		"AbCdEfGhIjKl_" + tail:       "",
		"xoxb-1234567890-" + tail:    "xoxb-",
		"-abc_" + tail:               "",
		"AKIA" + randomOf(alnum, 16): "",
	} {
		got, err := Fake(real)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got, want) || len(got) != len(real) {
			t.Errorf("%.16s: fake %.16s, want the prefix %q", real, got, want)
		}
		if fakePrefix(real) != want {
			t.Errorf("%.16s: kept %q, want %q", real, fakePrefix(real), want)
		}
	}
}

func TestAKeptFakeStandsInForANewRealValue(t *testing.T) {
	kept, err := Fake("ghp_" + randomOf(alnum, 36))
	if err != nil {
		t.Fatal(err)
	}
	newer := "ghp_" + randomOf(alnum, 36)
	if got, err := Keep(newer, kept); err != nil || got != kept {
		t.Fatalf("Keep = %q, %v; want the kept %q", got, err, kept)
	}
	if got, err := Keep(newer, ""); err != nil || got == "" || got == newer {
		t.Fatalf("with nothing kept: %q, %v", got, err)
	}
	// A kept fake that has become the real value, or copies eight bytes of it, is not used again.
	for _, real := range []string{kept, "ghp_" + kept[4:12] + randomOf(alnum, 28)} {
		if got, err := Keep(real, kept); err != nil || got == kept {
			t.Fatalf("Keep(%.12s) = %q, %v; want a new fake", real, got, err)
		}
	}
	if _, err := Keep("ghp_abc", kept); err == nil {
		t.Fatal("a value too short to fake was taken")
	}
}

func TestAFakeOfAValueWithASpaceSaysSo(t *testing.T) {
	real := "sk-ant-oat01-" + randomOf(base64url, 50) + " " + randomOf(base64url, 40)
	_, err := Fake(real)
	if err == nil || !strings.Contains(err.Error(), "a space or line break") || strings.Contains(err.Error(), real[13:30]) {
		t.Fatalf("Fake of a value with a space: %v", err)
	}
}

func TestAFakeKeepsASeparatorNoAlphabetHoldsWhereItIs(t *testing.T) {
	// A subscription token seen on a live machine has a # among base64url characters.
	real := "sk-ant-oat01-" + randomOf(base64url, 35) + "#" + randomOf(base64url, 43)
	got, err := Fake(real)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(real) || got[48] != '#' || !strings.HasPrefix(got, prefixOf(real)) {
		t.Fatalf("fake %q does not keep the length, the # at 48 and the prefix of the real value", got)
	}
	for i, r := range got[len(prefixOf(real)):] {
		if r != '#' && !strings.ContainsRune(base64url, r) {
			t.Fatalf("%q at %d is outside the alphabet", r, i)
		}
	}
	if got == real || copiesAWindow(real, got[len(prefixOf(real)):]) {
		t.Fatal("the fake copies the real value")
	}
	if _, err := Fake("sk-ant-oat01-" + "#" + randomOf(base64url, 8) + "#"); err == nil {
		t.Error("a value whose made-up part is too short was taken")
	}
}

// A variable may be a phrase that a person made up. Its stand-in says how long it is and whether it is all hexadecimal.
func TestAVariablesStandInKeepsOnlyAPublicTag(t *testing.T) {
	tail := randomOf(alnum, 40)
	for real, tag := range map[string]string{
		"correct-horse-battery-staple":       "",
		"hunter_secret_" + tail:              "",
		"tok_" + tail:                        "",
		"skills-" + tail:                     "",
		"GHP_" + tail:                        "",
		"my.pass:phrase/with#odd&ones+in=it": "",
		"eyJhbGciOi." + tail + "." + tail:    "",
		"ghp_" + tail:                        "ghp_",
		"github_pat_11" + tail:               "github_pat_",
		"sk-my-own-words-" + tail:            "sk-",
		"sk-ant-words-" + tail:               "sk-ant-",
		"sk-proj-" + tail:                    "sk-proj-",
		"sk_live_" + tail:                    "sk_live_",
		"xoxb-1234-" + tail:                  "xoxb-",
		randomOf(hexLower, 40):               "",
	} {
		got, err := KeepVariable(real, "")
		if err != nil {
			t.Fatal(err)
		}
		rest, ok := strings.CutPrefix(got, tag)
		want := alnum
		if !strings.ContainsFunc(real, func(r rune) bool { return !strings.ContainsRune(hexLower, r) }) {
			want = hexLower
		}
		if !ok || len(got) != len(real) || strings.ContainsFunc(rest, func(r rune) bool { return !strings.ContainsRune(want, r) }) || copiesAWindow(real, rest) {
			t.Errorf("%q: %q", real, got)
		}
		same := 0
		for range 20 {
			if again, _ := KeepVariable(real, ""); again[len(tag):len(tag)+4] == real[len(tag):len(tag)+4] {
				same++
			}
		}
		if same > 2 {
			t.Errorf("%q: what follows %q is kept", real, tag)
		}
		if again, err := KeepVariable(real, got); err != nil || again != got {
			t.Errorf("%q: %q, was %q", real, again, got)
		}
	}
	for _, bad := range []string{"shrt", "ghp_shrt", "one two three four five", "p\u00e4ssw\u00f6rter-und-mehr"} {
		if got, err := KeepVariable(bad, ""); err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("%q: %q, %v", bad, got, err)
		}
	}
}
