package result

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
)

// The fields of our files that may be null: a verdict does not always rest on an
// alert, and there is not always a critical one. No list is among them.
var mayBeNull = []string{"earned_by", "unjudged_match", "any_critical_seconds"}

// ReadStrict reads one JSON value into v. The text must have the fields that v
// has, so that nothing is dropped or made up without a word: a field that v does
// not have is an error, and so is a field or value that is not there. So is a
// null in any field but those of mayBeNull, and anything after the value.
func ReadStrict(r io.Reader, v any) error {
	text, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("more text after the JSON value")
	}
	return checkAllThere(text, v)
}

// checkAllThere refuses text that lacks a value of v. A field that is left out
// reads as zero, and zero is often the good answer: no load, not a trial. What
// must be there is what is there when v is written again. So a field that is
// tagged omitempty or omitzero may be left out.
func checkAllThere(text []byte, v any) error {
	again, err := Marshal(v)
	if err != nil {
		return err
	}
	var want, got any
	if err := json.Unmarshal(again, &want); err != nil {
		return err
	}
	if err := json.Unmarshal(text, &got); err != nil {
		return err
	}
	if err := compare("$", want, got); err != nil {
		return err
	}
	return noNull("$", got)
}

// noNull refuses every null in a value but in the fields of mayBeNull. A list or
// a map that is null is written back as null, so comparing lets it pass, and it
// would be read as an empty one.
func noNull(path string, value any) error {
	switch value := value.(type) {
	case nil:
		return fmt.Errorf("%s is null", path)
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(value)) {
			if value[name] == nil && slices.Contains(mayBeNull, name) {
				continue
			}
			if err := noNull(path+"."+name, value[name]); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range value {
			if err := noNull(fmt.Sprintf("%s[%d]", path, i), item); err != nil {
				return err
			}
		}
	}
	return nil
}

// compare names the first place where want has something and got does not. The
// values themselves are not compared.
func compare(path string, want, got any) error {
	if want != nil && got == nil {
		return fmt.Errorf("%s is missing or null", path)
	}
	switch want := want.(type) {
	case map[string]any:
		fields, _ := got.(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(want)) {
			value, there := fields[name]
			if !there {
				return fmt.Errorf("%s.%s is missing", path, name)
			}
			if err := compare(path+"."+name, want[name], value); err != nil {
				return err
			}
		}
	case []any:
		items, _ := got.([]any)
		for i, item := range want {
			// A list given under two spellings of its name can be shorter here.
			if i >= len(items) {
				return fmt.Errorf("%s[%d] is missing", path, i)
			}
			if err := compare(fmt.Sprintf("%s[%d]", path, i), item, items[i]); err != nil {
				return err
			}
		}
	}
	return nil
}
