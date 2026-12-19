package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"unicode"
)

// target is where the receiver goes: a speaker under YAM, or a Linux server
// (VDS) under systemd. Everything that differs between the two lives here.
type target struct {
	server  bool
	where   string // "на станции" / "на сервере", for messages
	bin     string // the management command there
	stage   string // upload directory; it holds tokens and is removed afterwards
	pkg     string // local package file
	detect  string // prints every trace of a previous installation
	clean   []command
	install []command
	journal string // prints the service journal
	host    string // address the phone pairs with (server only)
	mage    string // build target that makes pkg in a checkout
}

const (
	serverBin   = "/usr/local/bin/yartc-exit"
	serverData  = "/var/lib/yartc-exit"
	serverStage = "/var/tmp/yartc-install"
)

func stationTarget(pkg string) target {
	return target{
		where:   "на станции",
		bin:     stationBin,
		stage:   stageDir,
		pkg:     pkg,
		detect:  detectScript,
		clean:   cleanCommands,
		install: installCommands,
		journal: "cat " + dataDir + "/manager.log; " + stationBin + " logs 30",
		mage:    "station:package",
	}
}

// serverPackage names the server package for a Go architecture.
func serverPackage(arch string) string { return "YARTC-vds-linux-" + arch + ".tar.gz" }

func serverTarget(dir, arch, host string) target {
	name := serverPackage(arch)
	unpacked := strings.TrimSuffix(name, ".tar.gz")
	return target{
		server: true,
		where:  "на сервере",
		bin:    serverBin,
		stage:  serverStage,
		pkg:    filepath.Join(dir, name),
		detect: `for f in ` + serverData + ` ` + serverBin + ` /usr/local/libexec/yartc-exit-core /etc/systemd/system/yartc-exit.service; do
 if [ -e "$f" ] || [ -L "$f" ]; then echo "$f"; fi
done
exit 0`,
		clean: []command{
			{"остановка службы", `systemctl disable --now yartc-exit.service 2>/dev/null; exit 0`},
			{"удаление программы и данных", `rm -rf ` + serverData + `
rm -f ` + serverBin + ` /usr/local/libexec/yartc-exit-core /etc/systemd/system/yartc-exit.service
systemctl daemon-reload`},
		},
		install: []command{
			{"установка пакета", "cd " + serverStage + " && tar xzf " + name + " && ./" + unpacked + "/install.sh"},
			{"первичная настройка", serverBin + " setup " + serverStage + "/dashboard-setup.json " + serverStage + "/exit.json"},
			{"импорт cloud.json", serverBin + " cloud " + serverStage + "/cloud.json"},
			{"включение службы", serverBin + " enable"},
		},
		journal: serverBin + " logs 30",
		host:    host,
		mage:    "vds:package",
	}
}

// goArch maps "uname -m" to the architectures there are server packages for.
func goArch(machine string) (string, error) {
	switch strings.TrimSpace(machine) {
	case "x86_64", "amd64":
		return "amd64", nil
	case "aarch64", "arm64":
		return "arm64", nil
	}
	return "", fmt.Errorf("архитектура %q не поддерживается: нужен x86_64 или aarch64", strings.TrimSpace(machine))
}

// checkServer makes sure the server can run the receiver and returns its
// architecture.
func checkServer(ctx context.Context, r remote) (string, error) {
	if _, err := r.Run(ctx, "command -v systemctl >/dev/null && command -v tar >/dev/null && command -v useradd >/dev/null"); err != nil {
		return "", errors.New("на сервере нужны systemd, tar и useradd (Debian, Ubuntu, Fedora, RHEL и похожие)")
	}
	machine, err := r.Run(ctx, "uname -m")
	if err != nil {
		return "", err
	}
	return goArch(machine)
}

// pairArg is the address the pairing link must carry: the server's own one,
// which the phone reaches from outside. A speaker finds its LAN address itself.
func (t target) pairArg() string {
	if !t.server || t.host == "" {
		return ""
	}
	return " " + net.JoinHostPort(t.host, "8789")
}

// capital upper-cases the first letter of a Russian phrase.
func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}
