// Package files writes files inside one folder without leaving half a file behind.
package files

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
)

var (
	// ErrDifferent means the target exists with other content and overwrite was not asked for.
	ErrDifferent = errors.New("a different file is already there")
	// ErrInUse means the existing target could not be replaced, usually because a program such
	// as Excel holds it open.
	ErrInUse = errors.New("the file could not be replaced")
	// ErrWrite means the new content could not be written.
	ErrWrite = errors.New("the file could not be written")
)

// One save at a time, so two requests cannot both find the target free. It does not hold off
// other programs.
var mu sync.Mutex

// Save puts data in the file name under root. It writes a temporary file beside the target and
// renames it into place, so the target is the old content or the new, never a part. It reports
// false when the file already held exactly this content, so a repeated call does no harm.
func Save(root *os.Root, name string, data []byte, overwrite bool) (bool, error) {
	mu.Lock()
	defer mu.Unlock()

	exists := false
	st, err := root.Stat(name)
	switch {
	case err == nil:
		if !st.Mode().IsRegular() {
			return false, ErrDifferent
		}
		exists = true
		if st.Size() == int64(len(data)) {
			old, err := root.ReadFile(name)
			if err != nil {
				return false, ErrInUse
			}
			if bytes.Equal(old, data) {
				return false, nil
			}
		}
		if !overwrite {
			return false, ErrDifferent
		}
	case !errors.Is(err, fs.ErrNotExist):
		return false, err
	}

	tmp := fmt.Sprintf("%s.%s.tmp", name, rand.Text())
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, err
	}
	_, werr := f.Write(data)
	serr := f.Sync()
	cerr := f.Close()
	if werr != nil || serr != nil || cerr != nil {
		_ = root.Remove(tmp)
		return false, ErrWrite
	}
	if err := root.Rename(tmp, name); err != nil {
		_ = root.Remove(tmp)
		if exists {
			return false, ErrInUse
		}
		return false, ErrWrite
	}
	return true, nil
}
