package config

import (
	"errors"
	"os"
	"path/filepath"
)

// WriteFile writes data to path through a temp file .nt-tmp-* in the same folder, renamed over
// it, so a reader never sees half a file. The folder is created when missing. A file that is
// there keeps its mode; a new one gets mode.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".nt-tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	if err := errors.Join(werr, f.Close()); err != nil {
		os.Remove(tmp)
		return err
	}
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// WriteConfig writes a config file as WriteFile does. When path is a link, as a dotfiles setup
// has them, the file it leads to is written and the link stays.
func WriteConfig(path string, data []byte) error {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		path = p
	}
	return WriteFile(path, data, 0o600)
}
