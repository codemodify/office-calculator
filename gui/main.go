// Command office-calculator-gui is office-calculator's desktop UI, on
// goframework's desktop-ui: the calculator office-calculatord owns, in a
// window (Linux on Wayland and X11, Windows, macOS), the same one the
// terminal and web UIs show.
//
//	office-calculator-gui                                  the daemon on this machine
//	office-calculator-gui --daemon ws://host:50110/clients
//	office-calculator-gui --headless                       paint the window into office-calculator-gui.png and exit
//
// The keys are the keypad's (the daemon's calcapi.Keypad), as in the other
// UIs; Ctrl+C copies the value, Ctrl+V types what the clipboard holds.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/internal/link"
	"goframework.io/cliflags"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-platform-all"
	_ "goframework.io/desktop-ui-themes-all" // every look the person may have chosen (look.json, Settings › Appearance)
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/terminal"
)

// Version is office-calculator-gui's; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "dev" // the release's date (yyyy.mm.dd), set by build-all.sh's VERSION

type flags struct {
	Daemon   string `flagName:"daemon" flagDescription:"office-calculatord's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Token    string `flagName:"token" flagDescription:"the token office-calculatord admits a ws:// renderer by; by default the one in office-calculatord.token in the user's runtime folder"`
	Headless bool   `flagName:"headless" flagDescription:"Paint the window offscreen, write office-calculator-gui.png into the current folder and exit"`
}

func main() {
	style.UseToolIcons() // its bars, menus and buttons draw the toolkit's tool icons
	width := 0
	if size, err := terminal.SizeOf(os.Stdout); err == nil {
		width = size.Columns
	}
	if err := cliflags.Execute(command, cliflags.HelpWidth(width)); err != nil {
		fmt.Fprintln(os.Stderr, "office-calculator-gui:", err)
		os.Exit(1)
	}
}

func command() (*cliflags.Command, error) {
	return &cliflags.Command{
		Name:        "office-calculator-gui",
		Version:     Version, // --version (goframework R105)
		Description: "office-calculator in a window: the calculator office-calculatord owns",
		Flags:       &flags{},
		Examples:    []string{"office-calculator-gui", "office-calculator-gui --daemon ws://127.0.0.1:50110/clients", "office-calculator-gui --headless"},
		Handler:     func(invocation *cliflags.Invocation) error { return run(invocation.Flags.(*flags)) },
	}, nil
}

func run(given *flags) error {
	address := given.Daemon
	if address == "" {
		var err error
		if address, err = link.DefaultAddress(); err != nil {
			return err
		}
	}
	// the socket needs no token (only the user reaches it); a WebSocket,
	// which every user of the machine reaches, the one the user's programs
	// share (office-calculatord.token), unless one is given
	token, err := link.Token(address, given.Token)
	if err != nil {
		return err
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()

	// the theme: the calculator's own (Settings › Appearance, goframework
	// R218), light until one is picked (settings.go)
	themePath := themeFile()
	theme, err := lightByDefault(themePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "office-calculator-gui: %s: %v (light is used)\n", themePath, err)
	}
	application := ui.New(ui.Options{Headless: given.Headless, AppID: "net.codemodify.office-calculator", Theme: theme, WatchLook: true})
	// the size is the content's, fitted before the window shows (view.refit)
	window, err := application.NewWindow(platform.WindowOptions{Title: "office-calculator", Width: 480, Height: 560})
	if err != nil {
		return err
	}
	view := newView(window)
	view.themePath = themePath
	view.calculator = link.Start(ctx, link.Options{
		Address: address, Name: "desktop", Version: Version, Token: token,
		Ensure:    given.Daemon == "", // the default address: started when it does not answer (R115)
		State:     func(state calcapi.State) { application.Post(func() { view.show(state) }) },
		Connected: func(connected bool) { application.Post(func() { view.connected(connected) }) },
		Status:    func(text string, problem bool) { application.Post(func() { view.screen.setLink(text, problem) }) },
		Failed:    func(err error) { application.Post(func() { view.toast(err.Error()) }) },
	})
	view.start(ctx)
	view.attach()

	if given.Headless {
		// a moment for the daemon's state to come
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			application.PumpOnce()
			time.Sleep(20 * time.Millisecond)
		}
		view.refit()
		application.PumpOnce()
		if err := window.WritePNG("office-calculator-gui.png"); err != nil {
			return err
		}
		fmt.Println("wrote office-calculator-gui.png")
		return nil
	}
	return application.Run()
}
