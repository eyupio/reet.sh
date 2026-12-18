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

func prefixOf(s string) string {
	head := s[:min(16, len(s))]
	return s[:strings.LastIndexAny(head, "-_")+1]
}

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
