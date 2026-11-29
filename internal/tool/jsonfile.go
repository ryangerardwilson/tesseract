package tool

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// jsonMember is one top-level member of a JSON object file: the byte range of
// its value.
type jsonMember struct {
	key   string
	start int
	end   int
}

// jsonObject is a JSON object file with its top-level members located, so a
// member's value can be replaced without touching any other byte.
type jsonObject struct {
	data    []byte
	members []jsonMember
	close   int
}

func parseJSONObject(data []byte) (*jsonObject, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("not a JSON object")
	}
	obj := &jsonObject{data: data}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		end := int(dec.InputOffset())
		obj.members = append(obj.members, jsonMember{key: key, start: end - len(raw), end: end})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	obj.close = int(dec.InputOffset()) - 1
	if rest := bytes.TrimSpace(data[obj.close+1:]); len(rest) > 0 {
		return nil, fmt.Errorf("text after the JSON object")
	}
	return obj, nil
}

func (o *jsonObject) member(key string) (*jsonMember, error) {
	var found *jsonMember
	for i := range o.members {
		if o.members[i].key != key {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("key %q appears twice", key)
		}
		found = &o.members[i]
	}
	return found, nil
}

// value is the raw value of an owned member, or nil when it is absent.
func (o *jsonObject) value(key string) (json.RawMessage, error) {
	m, err := o.member(key)
	if err != nil || m == nil {
		return nil, err
	}
	return json.RawMessage(o.data[m.start:m.end]), nil
}

// indent is the leading whitespace of the line a member's value starts on,
// or two spaces for an empty object.
func (o *jsonObject) indent() string {
	if len(o.members) == 0 {
		return "  "
	}
	at := o.members[len(o.members)-1].start
	lineStart := bytes.LastIndexByte(o.data[:at], '\n') + 1
	line := o.data[lineStart:at]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

// set replaces an owned member's value, or adds the member after the last
// one. render gets the indent of the member's line.
func (o *jsonObject) set(key string, render func(indent string) string) error {
	m, err := o.member(key)
	if err != nil {
		return err
	}
	indent := o.indent()
	value := render(indent)
	var out []byte
	switch {
	case m != nil:
		if string(o.data[m.start:m.end]) == value {
			return nil
		}
		out = splice(o.data, m.start, m.end, value)
	case len(o.members) == 0:
		out = splice(o.data, o.close, o.close, "\n"+indent+jsonString(key)+": "+value+"\n")
	default:
		at := o.members[len(o.members)-1].end
		out = splice(o.data, at, at, ",\n"+indent+jsonString(key)+": "+value)
	}
	again, err := parseJSONObject(out)
	if err != nil {
		return err
	}
	*o = *again
	return nil
}

func splice(data []byte, start, end int, text string) []byte {
	out := append([]byte{}, data[:start]...)
	out = append(out, text...)
	return append(out, data[end:]...)
}

// jsonString is s as a JSON string, with <, >, and & left as they are.
func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// orderedStrings decodes a JSON object of strings or nulls in file order. A
// null is kept as the JSON text null.
func orderedStrings(raw json.RawMessage) ([][2]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("bindings is not an object")
	}
	var out [][2]string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		if string(value) != "null" {
			var s string
			if err := json.Unmarshal(value, &s); err != nil {
				return nil, fmt.Errorf("binding %q is not a string or null", key)
			}
			value = json.RawMessage(jsonString(s))
		}
		out = append(out, [2]string{key, string(value)})
	}
	return out, nil
}
