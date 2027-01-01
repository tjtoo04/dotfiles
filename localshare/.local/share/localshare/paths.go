package main

import (
	"os"
	"path/filepath"
	"strings"
)

type pathError struct {
	status int
	code   string
	msg    string
}

func (e *pathError) Error() string { return e.msg }

func errBadPath() error {
	return &pathError{status: 400, code: "bad_path", msg: "Invalid path"}
}

func errOutsideRoot() error {
	return &pathError{status: 403, code: "outside_root", msg: "Path leaves the shared folder"}
}

func isStagingRel(rel string) bool {
	return rel == stagingDir || strings.HasPrefix(rel, stagingDir+"/")
}

func validateRel(rel string) error {
	if strings.ContainsRune(rel, 0) {
		return errBadPath()
	}
	if isStagingRel(rel) {
		return errBadPath()
	}
	for seg := range strings.SplitSeq(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return errBadPath()
		}
	}
	return nil
}

// resolveSafe maps a slash-separated relative path to a path inside root.
// It rejects traversal segments and symlinks that resolve outside root.
func resolveSafe(root, rel string) (string, error) {
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" {
		return root, nil
	}
	if err := validateRel(rel); err != nil {
		return "", err
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if !within(root, abs) {
		return "", errBadPath()
	}

	// Find the deepest existing ancestor and resolve its symlinks.
	cur := abs
	for {
		_, err := os.Lstat(cur)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	resolved, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", errOutsideRoot()
	}
	if !within(root, resolved) {
		return "", errOutsideRoot()
	}
	tail, err := filepath.Rel(cur, abs)
	if err != nil {
		return "", errBadPath()
	}
	final := filepath.Join(resolved, tail)
	if !within(root, final) {
		return "", errOutsideRoot()
	}
	return final, nil
}

// resolveEntry returns the path of a named entry without resolving a final symlink.
// A final symlink must point inside root.
func resolveEntry(root, rel string) (string, error) {
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" {
		return "", errBadPath()
	}
	if err := validateRel(rel); err != nil {
		return "", err
	}
	parentRel, base := "", rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		parentRel, base = rel[:i], rel[i+1:]
	}
	parentPath, err := resolveSafe(root, parentRel)
	if err != nil {
		return "", err
	}
	entry := filepath.Join(parentPath, base)
	if !within(root, entry) {
		return "", errBadPath()
	}
	info, err := os.Lstat(entry)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(entry)
		if err != nil || !within(root, target) {
			return "", errOutsideRoot()
		}
	}
	return entry, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
