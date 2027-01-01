package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// copyTree writes root from the bundle into dest. A file that already
// exists is left in place. It does not write through a symlink below dir,
// the directory the command runs in. Returned paths are relative to dest.
func copyTree(fsys fs.FS, root, dir, dest string) ([]string, error) {
	var written []string
	err := fs.WalkDir(fsys, root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(name, root)
		rel = strings.TrimPrefix(rel, "/")
		target := dest
		if rel != "" {
			target = filepath.Join(dest, filepath.FromSlash(rel))
		}
		if entry.IsDir() {
			if err := checkWrite(dir, target); err != nil {
				return err
			}
			return os.MkdirAll(target, 0o755)
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := checkWrite(dir, target); err != nil {
			return err
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		shown, err := filepath.Rel(dest, target)
		if err != nil {
			return err
		}
		written = append(written, filepath.ToSlash(shown))
		return nil
	})
	return written, err
}
