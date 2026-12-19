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

// tools says where the packages and the two helper programs come from:
// the repository (built with Go) or the files embedded in a release binary.
type tools struct {
	dir      string   // working directory of the helpers
	pkg      string   // YARTC-station.yampkg
	packages string   // directory with the server packages, YARTC-vds-linux-*.tar.gz
	prepare  []string // yartc-prepare command line
	cloud    []string // yartc-cloud command line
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
		dir:      root,
		pkg:      filepath.Join(root, "dist", packageFile),
		packages: filepath.Join(root, "dist"),
		prepare:  []string{"go", "run", "./cmd/yartc-prepare"},
		cloud:    []string{"go", "run", "./cmd/yartc-cloud"},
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
		pkg:      filepath.Join(tmp, packageFile),
		packages: tmp,
		prepare:  []string{filepath.Join(tmp, "yartc-prepare"+suffix)},
		cloud:    []string{filepath.Join(tmp, "yartc-cloud"+suffix)},
		bundled:  true,
	}
	for _, path := range []string{t.pkg, t.prepare[0], t.cloud[0]} {
		data, err := fs.ReadFile(files, filepath.Base(path))
		if err == nil {
			err = os.WriteFile(path, data, 0700)
		}
		if err != nil {
			cleanup()
			return tools{}, nil, err
		}
	}
	// Server packages are optional: without them only a speaker can be set up.
	for _, arch := range []string{"amd64", "arm64"} {
		name := serverPackage(arch)
		if data, err := fs.ReadFile(files, name); err == nil {
			if err := os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
				cleanup()
				return tools{}, nil, err
			}
		}
	}
	return t, cleanup, nil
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
