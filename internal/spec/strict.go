package spec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ReadStrict reads a YAML file that holds one document into into. It refuses a
// field that into does not have, and a list item with no value. whole names the
// fields at the top that must be written as whole numbers, because the library
// would cut 2.9 down to 2. What is already in into stays where the file says
// nothing, which the expected scores use.
func ReadStrict(path string, into any, whole ...string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	decoder.KnownFields(true)
	if err := decoder.Decode(into); err != nil {
		return err // io.EOF for an empty file
	}
	var next yaml.Node
	switch err := decoder.Decode(&next); {
	case err == nil:
		return errors.New("there is a second YAML document")
	case !errors.Is(err, io.EOF):
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(text, &document); err != nil {
		return err
	}
	// The library drops such an item, so the list would be shorter than written.
	if field := emptyItem(&document, ""); field != "" {
		return fmt.Errorf("%s is empty", field)
	}
	var written map[string]any
	if err := document.Decode(&written); err != nil {
		return err
	}
	for _, name := range whole {
		if _, ok := written[name].(int); !ok {
			return fmt.Errorf("%s must be there, as a whole number", name)
		}
	}
	return nil
}

// emptyItem names the first list item below node that has no value, or gives "".
// field is the name of node itself. ShortTag sees through an alias.
func emptyItem(node *yaml.Node, field string) string {
	for i, child := range node.Content {
		name := field
		switch {
		case node.Kind == yaml.SequenceNode:
			name = fmt.Sprintf("%s[%d]", field, i)
			if child.ShortTag() == "!!null" {
				return name
			}
		case node.Kind == yaml.MappingNode && i%2 == 1: // a value, after its key
			name = strings.TrimPrefix(field+"."+node.Content[i-1].Value, ".")
		}
		if found := emptyItem(child, name); found != "" {
			return found
		}
	}
	return ""
}
