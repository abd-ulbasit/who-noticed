package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Files lists every file under dir with its size and checksum, sorted by path.
// It is the list that a manifest holds.
func Files(dir string) ([]File, error) {
	names, err := filePaths(dir)
	if err != nil {
		return nil, err
	}
	var files []File
	for _, name := range names {
		size, sum, err := sumFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		files = append(files, File{Path: name, Bytes: size, SHA256: sum})
	}
	return files, nil
}

// filePaths gives the path of every file under dir, with "/" between its parts,
// sorted. A link, or anything else that is not a plain file, is an error: what it
// shows can change while the folder stays the same.
func filePaths(dir string) ([]string, error) {
	var names []string
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir():
			return nil
		case !entry.Type().IsRegular():
			return fmt.Errorf("%s is not a regular file", name)
		}
		names = append(names, name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the files in %s: %w", dir, err)
	}
	slices.Sort(names)
	return names, nil
}

// sumFile gives the size and the SHA-256 of a file.
func sumFile(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return 0, "", fmt.Errorf("read %s: %w", path, err)
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}
