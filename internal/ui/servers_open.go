package ui

import (
	"runtime"

	"github.com/lfdominguez/desk/internal/infra"
	"github.com/lfdominguez/desk/internal/nowin"
	"github.com/lfdominguez/desk/internal/orgs"
)

// servers_open.go: the servers file opened in the desktop's text editor,
// from the server list's header and the server form's foot, for what the
// form doesn't show (other keywords, Includes, Match blocks).

// textOpener is goos's command that opens a text file: ssh_config has no
// extension, which macOS's open and Windows' explorer don't take for text.
func textOpener(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"open", "-t"}
	case "windows":
		return []string{"notepad"}
	}
	return []string{"xdg-open"}
}

// openText opens path in a text editor (a var tests replace): the opener's
// start fails when it isn't there. The opener is waited for off the UI
// goroutine, so it doesn't stay a zombie.
var openText = func(path string) error {
	c := textOpener(runtime.GOOS)
	cmd := nowin.Command(c[0], append(c[1:], path)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// openServersFile opens org's servers file, made first when it has none.
func (u *ui) openServersFile(org string) {
	path, err := infra.ServersOpen(orgs.Dir(u.root, org, ""))
	if err != nil {
		u.showToast("The servers file: "+err.Error(), true)
		return
	}
	if u.pickInline == org {
		u.pickNoFile = ""
	}
	if err := openText(path); err != nil {
		u.showToast("Opening "+path+": "+err.Error(), true)
	}
}
