package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// BedSHA256 sums up the test bed of the repository at root: every file in bed/
// except facts.*, and the two files in scripts/ that say which tools build it. A
// quiet run counts only for recordings with the same sum. Any change counts, also
// of a comment: simple, and it errs towards new quiet runs.
func BedSHA256(root string) (string, error) {
	sum, err := bedSHA256(root)
	if err != nil {
		return "", fmt.Errorf("checksum of the test bed in %s: %w", root, err)
	}
	return sum, nil
}

func bedSHA256(root string) (string, error) {
	bed, err := Files(filepath.Join(root, "bed"))
	if err != nil {
		return "", err
	}
	var lines []string
	line := func(sum, name string) { lines = append(lines, sum+"  "+name+"\n") }
	for _, file := range bed {
		if !strings.HasPrefix(path.Base(file.Path), "facts.") {
			line(file.SHA256, "bed/"+file.Path)
		}
	}
	for _, name := range []string{"scripts/tools.txt", "scripts/get-tools.sh"} {
		_, sum, err := sumFile(filepath.Join(root, name))
		if err != nil {
			return "", err
		}
		line(sum, name)
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(sum[:]), nil
}
