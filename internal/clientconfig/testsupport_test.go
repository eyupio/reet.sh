package clientconfig

import "io"

// HasToken reports whether a token was found without prompting.
func (c Connection) HasToken() bool { return c.TokenFrom != "" }

// ResolveToken returns the token to use, looking at the explicit value,
// REET_TOKEN, an env file, the saved token and finally a terminal prompt.
func ResolveToken(explicit, envFile string, in io.Reader, out io.Writer) (string, error) {
	token, _, err := ResolveTokenSource(explicit, envFile, in, out)
	return token, err
}
