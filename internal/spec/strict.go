package spec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v3"
)

// readStrict reads a file that holds one YAML document into into. It refuses a
// field that into does not have. whole names the fields at the top that must be
// written as whole numbers, because the library would cut 2.9 down to 2.
func readStrict(path string, into any, whole ...string) error {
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
	var written map[string]any
	if err := yaml.Unmarshal(text, &written); err != nil {
		return err
	}
	for _, name := range whole {
		if _, ok := written[name].(int); !ok {
			return fmt.Errorf("%s must be there, as a whole number", name)
		}
	}
	return nil
}
