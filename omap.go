package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// omap is a JSON object that keeps its key order, so generated openHAB
// components look exactly like the ones the openHAB editor writes.
type kv struct {
	K string
	V any
}
type omap []kv

func (m omap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, e := range m {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(e.K)
		b.Write(k)
		b.WriteByte(':')
		v, err := json.Marshal(e.V)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

var yamlPlain = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_ .\-()/]*$`)

// words a YAML reader would turn into booleans or null if left unquoted
var yamlReserved = map[string]bool{
	"true": true, "false": true, "null": true, "yes": true, "no": true,
	"on": true, "off": true, "y": true, "n": true, "~": true,
}

func yamlScalar(v any) string {
	switch t := v.(type) {
	case string:
		if t != "" && yamlPlain.MatchString(t) && !strings.HasSuffix(t, " ") && !yamlReserved[strings.ToLower(t)] {
			return t
		}
		b, _ := json.Marshal(t)
		return string(b)
	case int:
		return strconv.Itoa(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return "null"
	}
	return fmt.Sprint(v)
}

// toYAML renders the block the way the openHAB page editor shows it.
func toYAML(v any, indent int, b *strings.Builder) {
	pad := strings.Repeat("  ", indent)
	switch t := v.(type) {
	case omap:
		for _, e := range t {
			switch c := e.V.(type) {
			case omap:
				if len(c) == 0 {
					fmt.Fprintf(b, "%s%s: {}\n", pad, e.K)
					continue
				}
				fmt.Fprintf(b, "%s%s:\n", pad, e.K)
				toYAML(c, indent+1, b)
			case []any:
				if len(c) == 0 {
					fmt.Fprintf(b, "%s%s: []\n", pad, e.K)
					continue
				}
				fmt.Fprintf(b, "%s%s:\n", pad, e.K)
				toYAML(c, indent+1, b)
			default:
				fmt.Fprintf(b, "%s%s: %s\n", pad, e.K, yamlScalar(c))
			}
		}
	case []any:
		for _, it := range t {
			if m, ok := it.(omap); ok {
				var sub strings.Builder
				toYAML(m, indent+1, &sub)
				s := sub.String()
				// "- " replaces the first line's indentation
				s = strings.TrimPrefix(s, pad+"  ")
				fmt.Fprintf(b, "%s- %s", pad, s)
			} else {
				fmt.Fprintf(b, "%s- %s\n", pad, yamlScalar(it))
			}
		}
	}
}
