package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/engine"
	"phillychi3/moredesk/internal/platform/desktop"
	"phillychi3/moredesk/internal/platform/windows"
	"phillychi3/moredesk/internal/plugins"
	"phillychi3/moredesk/internal/settings"
	"phillychi3/moredesk/internal/view"
)

func main() {
	desktop.RunHelper()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	app, err := compose()
	if err != nil {
		log.Fatal(err)
	}
	mygo.Use(native.Plugin) // 背景檢查更新，開發版不會檢查
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             "MoreDesk",
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			Width:             980,
			Height:            720,
			MinWidth:          760,
			MinHeight:         520,
			StateKey:          "main",
			Content:           ui.View(app.View),
		})
		app.Attach(win)
		windows.SquareCorners(win.NativeHandle()) // 取得代碼時視窗就會顯示，所以放在 Attach 之後
		mygo.App.OnSecondInstance(func([]string, string) {
			win.Restore()
			win.Focus()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func compose() (*view.App, error) {
	env, err := windows.NewEnvironment()
	if err != nil {
		return nil, err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	recycle, err := desktop.NewRecycleRemover()
	if err != nil {
		return nil, err
	}
	removers := []core.Remover{recycle, windows.PermanentRemover{}}
	deps := plugins.Deps{Env: env, Processes: windows.Processes{}, Commands: windows.Commands{}}
	local := os.Getenv("LOCALAPPDATA")
	eng, err := engine.New(engine.Options{
		Plugins:  plugins.Builtin(deps),
		Removers: removers,
		Sizer:    windows.NewSizer(32),
		Guard: engine.NewGuard(
			[]string{env.Home(), configDir, local, filepath.Join(env.Home(), "Documents")},
			[]string{os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")},
		),
		Skip: engine.SkipPolicy{Home: env.Home(), Paths: []string{
			filepath.Dir(configDir),
			filepath.Join(env.Home(), "go", "pkg"),
			filepath.Join(env.Home(), "scoop"),
		}},
		MinBytes: 1 << 20,
	})
	if err != nil {
		return nil, err
	}
	if err := view.LoadFonts(); err != nil {
		return nil, err
	}
	return view.New(view.Deps{
		Engine: eng,
		Settings: settings.NewFile(filepath.Join(configDir, "MoreDesk", "settings.json"), settings.Settings{
			Roots:     []string{env.Home()},
			RemoverID: removers[0].Info().ID,
		}),
		Shell:     desktop.Shell{},
		Volumes:   windows.Volumes{},
		Reporters: plugins.Reporters(deps),
		Home:      env.Home(),
	}), nil
}
