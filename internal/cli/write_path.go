package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writePath joins rel to dir for a write. It refuses a rel that is
// absolute or leaves dir, and a symlink in any part of the path below dir.
func writePath(dir, rel string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("will not write outside this directory: %s", rel)
	}
	target := filepath.Join(dir, filepath.FromSlash(rel))
	return target, checkWrite(dir, target)
}

// checkWrite refuses target when a part of its path below dir is a
// symlink, so a write cannot follow a link out of dir or onto another
// file. A part that does not exist yet ends the check.
func checkWrite(dir, target string) error {
	rel, err := filepath.Rel(dir, target)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("will not write outside this directory: %s", filepath.ToSlash(target))
	}
	if rel == "." {
		return nil
	}
	current := dir
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			shown, err := filepath.Rel(dir, current)
			if err != nil {
				return err
			}
			return fmt.Errorf("will not write through a symlink: %s", filepath.ToSlash(shown))
		}
	}
	return nil
}
