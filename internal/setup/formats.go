package setup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/pelletier/go-toml/v2"
)

func supportedFormat(format, agent string) bool {
	return format == "json" || format == "jsonc" && agent == "opencode" || format == "toml" && agent == "codex"
}

func parseSource(data []byte, format string) (map[string]any, error) {
	if len(data) > maxConfigBytes {
		return nil, fmt.Errorf("file too large")
	}
	switch format {
	case "json":
		return parseConfig(data)
	case "jsonc":
		clean, err := stripJSONC(data)
		if err != nil {
			return nil, err
		}
		return parseConfig(clean)
	case "toml":
		var object map[string]any
		if err := toml.Unmarshal(data, &object); err != nil {
			return nil, err
		}
		nodes := 0
		if err := checkConfigTree(object, 0, &nodes); err != nil {
			return nil, err
		}
		return object, nil
	default:
		return nil, fmt.Errorf("unsupported format")
	}
}

// The TOML library bounds value nesting during decoding. Apply the inventory's
// tighter limits to the decoded tree too, including dotted-key/table depth.
func checkConfigTree(value any, depth int, nodes *int) error {
	*nodes++
	if depth > 64 || *nodes > 20000 {
		return fmt.Errorf("complexity limit")
	}
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			if err := checkConfigTree(child, depth+1, nodes); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := checkConfigTree(child, depth+1, nodes); err != nil {
				return err
			}
		}
	}
	return nil
}

// Remove JSONC comments and trailing commas without touching quoted strings.
// Replacing bytes with spaces preserves token boundaries: 1/*x*/2 stays invalid.
// The strict JSON decoder still checks syntax, duplicates and resource limits.
func stripJSONC(data []byte) ([]byte, error) {
	out := append([]byte(nil), data...)
	quoted, escaped := false, false
	// Index loop: the body steps through a comment, which range cannot express.
	for i := 0; i < len(out); i++ {
		if quoted {
			if escaped {
				escaped = false
			} else if out[i] == '\\' {
				escaped = true
			} else if out[i] == '"' {
				quoted = false
			}
			continue
		}
		if out[i] == '"' {
			quoted = true
			continue
		}
		if out[i] != '/' || i+1 >= len(out) {
			continue
		}
		switch out[i+1] {
		case '/':
			for i < len(out) && out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
				i++
			}
		case '*':
			out[i], out[i+1] = ' ', ' '
			i += 2
			for i+1 < len(out) && !(out[i] == '*' && out[i+1] == '/') {
				if out[i] != '\n' && out[i] != '\r' {
					out[i] = ' '
				}
				i++
			}
			if i+1 >= len(out) {
				return nil, fmt.Errorf("unterminated comment")
			}
			out[i], out[i+1] = ' ', ' '
			i++
		}
	}
	quoted, escaped = false, false
	var previous byte
	for i := range out {
		c := out[i]
		if quoted {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
				previous = c
			}
			continue
		}
		if c == '"' {
			quoted = true
		}
		notAfterOpen := previous != '[' && previous != '{'
		notAfterSeparator := previous != ',' && previous != ':'
		afterValue := notAfterOpen && notAfterSeparator
		if c == ',' && afterValue {
			j := i + 1
			for j < len(out) && jsonSpace(out[j]) {
				j++
			}
			closing := j < len(out) && (out[j] == ']' || out[j] == '}')
			if closing {
				out[i] = ' '
			}
		}
		if !jsonSpace(c) {
			previous = c
		}
	}
	return out, nil
}

func jsonSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// keyOrder is the order the keys of one JSON object, and of the objects inside
// it, were written in. Objects inside arrays are not tracked.
type keyOrder struct {
	keys     []string
	children map[string]*keyOrder
}

func readKeyOrder(dec *json.Decoder) (*keyOrder, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil, nil
	}
	if delim == '[' {
		for dec.More() {
			if _, err := readKeyOrder(dec); err != nil {
				return nil, err
			}
		}
		_, err := dec.Token()
		return nil, err
	}
	order := &keyOrder{children: map[string]*keyOrder{}}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := name.(string)
		child, err := readKeyOrder(dec)
		if err != nil {
			return nil, err
		}
		order.keys = append(order.keys, key)
		order.children[key] = child
	}
	_, err = dec.Token()
	return order, err
}

func writeOrdered(out *bytes.Buffer, value any, order *keyOrder) error {
	object, ok := value.(map[string]any)
	if !ok {
		data, err := json.Marshal(value)
		out.Write(data)
		return err
	}
	var keys []string
	seen := map[string]bool{}
	if order != nil {
		for _, key := range order.keys {
			if _, present := object[key]; present && !seen[key] {
				keys, seen[key] = append(keys, key), true
			}
		}
	}
	var added []string
	for key := range object {
		if !seen[key] {
			added = append(added, key)
		}
	}
	sort.Strings(added)
	keys = append(keys, added...)
	out.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := json.Marshal(key)
		if err != nil {
			return err
		}
		out.Write(name)
		out.WriteByte(':')
		var child *keyOrder
		if order != nil {
			child = order.children[key]
		}
		if err := writeOrdered(out, object[key], child); err != nil {
			return err
		}
	}
	out.WriteByte('}')
	return nil
}

// orderedJSON writes content as indented JSON with the keys of every object in
// the order original has them. Keys original lacks follow, sorted; keys only
// original has are dropped; arrays are written as content has them. jsonc
// original is read with its comments and trailing commas ignored, and none of
// them is written back.
func orderedJSON(original []byte, format string, content map[string]any) ([]byte, error) {
	if _, err := parseSource(original, format); err != nil {
		return nil, fmt.Errorf("read the file being merged into: %w", err)
	}
	clean := original
	if format == "jsonc" {
		var err error
		if clean, err = stripJSONC(original); err != nil {
			return nil, err
		}
	}
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.UseNumber()
	order, err := readKeyOrder(dec)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read the key order: %w", err)
	}
	var compact bytes.Buffer
	if err := writeOrdered(&compact, content, order); err != nil {
		return nil, fmt.Errorf("encode JSON restore content: %w", err)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
