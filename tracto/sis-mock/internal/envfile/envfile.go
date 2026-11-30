// Package envfile loads KEY=VALUE lines from a .env file. A real environment variable wins.
package envfile

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// Load reads .env from the working directory, up to three parent folders and the folder of the
// executable. A variable already set in the environment is never replaced.
func Load() {
	dir, err := os.Getwd()
	if err == nil {
		for i := 0; i < 4; i++ {
			loadFile(filepath.Join(dir, ".env"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		loadFile(filepath.Join(filepath.Dir(exe), ".env"))
	}
}

func loadFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), "\"'")
		if _, set := os.LookupEnv(k); !set && k != "" {
			os.Setenv(k, v)
		}
	}
}

// Get returns the variable or the default when it is empty.
func Get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
