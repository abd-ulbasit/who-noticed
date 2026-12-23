package recording

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// The most that the files of an archive may hold together. The one recording we
// had when this was written was 18 MB (docs/PRD.md).
const maxUnpacked = 2 << 30

// Pack writes the files of dir into a tar.gz archive and gives the SHA-256 of
// the archive. The same files give the same bytes: names are sorted, and times,
// owners and permissions of the disk are left out.
func Pack(dir, archive string) (string, error) {
	sum, err := pack(dir, archive)
	if err != nil {
		return "", fmt.Errorf("pack %s into %s: %w", dir, archive, err)
	}
	return sum, nil
}

func pack(dir, archive string) (string, error) {
	names, err := filePaths(dir)
	if err != nil {
		return "", err
	}
	file, err := os.Create(archive)
	if err != nil {
		return "", err
	}
	sum, err := write(file, dir, names)
	if err != nil {
		return "", errors.Join(err, os.Remove(archive))
	}
	return sum, nil
}

// write writes the named files of dir into file, closes it and gives its SHA-256.
func write(file *os.File, dir string, names []string) (string, error) {
	defer file.Close() // for the returns below. The Close that counts is checked
	hash := sha256.New()
	zipped := gzip.NewWriter(io.MultiWriter(file, hash))
	out := tar.NewWriter(zipped)
	for _, name := range names {
		if err := add(out, dir, name); err != nil {
			return "", err
		}
	}
	// In this order: each one writes its last bytes into the next.
	if err := errors.Join(out.Close(), zipped.Close(), file.Close()); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// add writes one file of dir into the archive.
func add(out *tar.Writer, dir, name string) error {
	file, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	header := &tar.Header{Name: name, Typeflag: tar.TypeReg, Size: info.Size(), Mode: 0o644}
	if err := out.WriteHeader(header); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	if _, err := io.Copy(out, file); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	return nil
}

// Unpack writes the files of an archive into dir, which must not be there yet.
// The archive is a download, so it is not trusted: its checksum must be
// wantSHA256 before anything in it is read, and it may hold only plain files
// with names inside dir. When it is refused, dir is removed again.
func Unpack(archive, wantSHA256, dir string) error {
	if err := unpack(archive, wantSHA256, dir); err != nil {
		return fmt.Errorf("unpack %s into %s: %w", archive, dir, err)
	}
	return nil
}

func unpack(archive, wantSHA256, dir string) error {
	_, sum, err := sumFile(archive)
	if err != nil {
		return err
	}
	if sum != wantSHA256 {
		return fmt.Errorf("the archive has sha256 %s, want %s", sum, wantSHA256)
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	// Mkdir and not MkdirAll: a folder that is there may hold other files.
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	if err := extract(tar.NewReader(zipped), dir); err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}
	return nil
}

func extract(in *tar.Reader, dir string) error {
	left := int64(maxUnpacked)
	for {
		header, err := in.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		// ValidPath refuses a leading "/" and any part that is "..".
		if !fs.ValidPath(header.Name) {
			return fmt.Errorf("%q is not a name inside the folder", header.Name)
		}
		if header.Typeflag != tar.TypeReg {
			return fmt.Errorf("%s is not a regular file", header.Name)
		}
		if header.Size > left {
			return fmt.Errorf("the files hold more than %d bytes", maxUnpacked)
		}
		left -= header.Size
		if err := writeNew(filepath.Join(dir, header.Name), in); err != nil {
			return err
		}
	}
}

// writeNew writes content into a file that is not there yet, so that no entry of
// an archive can write over another.
func writeNew(path string, content io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Close())
}
