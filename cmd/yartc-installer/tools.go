package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// tools says where the station package and the two helper programs come from:
// the repository (built with Go) or the files embedded in a release binary.
type tools struct {
	dir      string            // working directory of the helpers
	pkg      string            // YARTC-station.yampkg, the package to deploy
	packages map[string]string // platform id -> embedded package path (bundled only)
	prepare  []string          // yartc-prepare command line
	cloud    []string          // yartc-cloud command line
	bundled  bool
}

// findTools returns the tools and a function that removes extracted files.
func findTools(files fs.FS) (tools, func(), error) {
	cwd, err := os.Getwd()
	if err != nil {
		return tools{}, nil, err
	}
	if files != nil {
		return extractTools(files, cwd)
	}
	root, err := findRepo(cwd)
	if err != nil {
		return tools{}, nil, err
	}
	if _, err := exec.LookPath("go"); err != nil {
		return tools{}, nil, errors.New("не найден go: установите Go 1.27.3+ и добавьте его в PATH")
	}
	return tools{
		dir:     root,
		pkg:     filepath.Join(root, "dist", packageFile),
		prepare: []string{"go", "run", "./cmd/yartc-prepare"},
		cloud:   []string{"go", "run", "./cmd/yartc-cloud"},
	}, func() {}, nil
}

func extractTools(files fs.FS, cwd string) (tools, func(), error) {
	tmp, err := os.MkdirTemp("", "yartc-installer-*")
	if err != nil {
		return tools{}, nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	t := tools{
		dir:      cwd,
		pkg:      filepath.Join(tmp, packageFile), // filled by pickPackage after detection
		packages: map[string]string{},
		prepare:  []string{filepath.Join(tmp, "yartc-prepare"+suffix)},
		cloud:    []string{filepath.Join(tmp, "yartc-cloud"+suffix)},
		bundled:  true,
	}
	for _, path := range []string{t.prepare[0], t.cloud[0]} {
		if err := extractFile(files, filepath.Base(path), path); err != nil {
			cleanup()
			return tools{}, nil, err
		}
	}
	// One station package per known platform; pickPackage selects the right one
	// after the speaker is detected.
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		cleanup()
		return tools{}, nil, err
	}
	for _, e := range entries {
		platform, ok := platformFromPackage(e.Name())
		if !ok {
			continue
		}
		dst := filepath.Join(tmp, e.Name())
		if err := extractFile(files, e.Name(), dst); err != nil {
			cleanup()
			return tools{}, nil, err
		}
		t.packages[platform] = dst
	}
	if len(t.packages) == 0 {
		cleanup()
		return tools{}, nil, errors.New("в сборке нет пакетов станции")
	}
	return t, cleanup, nil
}

func extractFile(files fs.FS, name, dst string) error {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0700)
}

// platformFromPackage parses a bundled "YARTC-station-<platform>.yampkg" name.
func platformFromPackage(name string) (string, bool) {
	const prefix, suffix = "YARTC-station-", ".yampkg"
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return "", false
	}
	id := name[len(prefix) : len(name)-len(suffix)]
	return id, id != ""
}

func findRepo(dir string) (string, error) {
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.HasPrefix(strings.TrimSpace(string(data)), "module yartc") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("запустите установщик из каталога репозитория YaRTC")
		}
		dir = parent
	}
}
