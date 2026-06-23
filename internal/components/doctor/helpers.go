package doctor

import (
	"os"
	"path/filepath"
)

func absPath(p string) (string, error) {
	return filepath.Abs(p)
}

func fileExists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}
