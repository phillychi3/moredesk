package plugins

import (
	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/apps"
	"phillychi3/moredesk/internal/plugins/docker"
	"phillychi3/moredesk/internal/plugins/gamedev"
	"phillychi3/moredesk/internal/plugins/languages"
	"phillychi3/moredesk/internal/plugins/system"
)

type Deps struct {
	Env       core.Environment
	Processes core.ProcessLister
	Commands  core.CommandRunner
}

// Builtin 的順序就是畫面上的順序；同一個資料夾符合多個 plugin 時，由前面的認領。
func Builtin(d Deps) []core.Plugin {
	return []core.Plugin{
		languages.Rust(d.Env, d.Processes),
		languages.Node(d.Env),
		languages.Python(d.Env),
		languages.Go(d.Env, d.Processes),
		languages.Java(d.Env, d.Processes),
		languages.DotNet(d.Env, d.Processes),
		languages.Cpp(d.Env, d.Processes),
		languages.Dart(d.Env),
		languages.PHP(d.Env),
		languages.Ruby(d.Env),
		languages.Others(d.Env),
		gamedev.Unity(d.Env, d.Processes),
		gamedev.Unreal(d.Env, d.Processes),
		apps.VRChat(d.Env, d.Processes),
		apps.VSCode(d.Env, d.Processes),
		apps.Models(d.Env),
		system.Graphics(d.Env),
		system.Updates(d.Env),
		system.Windows(d.Env),
	}
}

func Reporters(d Deps) []core.Reporter {
	return []core.Reporter{docker.New(d.Env, d.Commands)}
}
