package apps

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"phillychi3/moredesk/internal/core"
	"phillychi3/moredesk/internal/plugins/toolkit"
)

func Models(env core.Environment) core.Plugin {
	cache := toolkit.EnvDir(env, "XDG_CACHE_HOME", filepath.Join(env.Home(), ".cache"))
	hf := toolkit.EnvDir(env, "HF_HOME", filepath.Join(cache, "huggingface"))
	hub := toolkit.EnvDir(env, "HF_HUB_CACHE", filepath.Join(hf, "hub"))
	ollama := toolkit.EnvDir(env, "OLLAMA_MODELS", filepath.Join(env.Home(), ".ollama", "models"))
	const again = "再次使用時會重新下載"
	return &toolkit.Toolchain{
		ID: "models", Name: "AI 模型", Description: "Hugging Face、Ollama、LM Studio 等下載的模型", Group: group,
		Caches: []toolkit.Cache{
			{Title: "Hugging Face 下載暫存", Path: toolkit.EnvDir(env, "HF_XET_CACHE", filepath.Join(hf, "xet")), Note: "只用來加速下載"},
			{Title: "Hugging Face 資料集處理結果", Path: toolkit.EnvDir(env, "HF_DATASETS_CACHE", filepath.Join(hf, "datasets")), Risk: core.RiskDownload,
				Note: "再次使用時會重新下載並處理"},
			{Title: "PyTorch Hub", Path: filepath.Join(toolkit.EnvDir(env, "TORCH_HOME", filepath.Join(cache, "torch")), "hub"), Risk: core.RiskDownload, Note: again},
			{Title: "Whisper", Path: filepath.Join(cache, "whisper"), Risk: core.RiskDownload, Note: again},
			{Title: "ModelScope", Path: filepath.Join(toolkit.EnvDir(env, "MODELSCOPE_CACHE", filepath.Join(cache, "modelscope")), "hub"), Risk: core.RiskDownload, Note: again},
		},
		Find: func() []toolkit.Cache {
			return slices.Concat(huggingFace(hub), ollamaModels(ollama),
				lmStudio(filepath.Join(env.Home(), ".lmstudio", "models")), lmStudio(filepath.Join(cache, "lm-studio", "models")))
		},
	}
}

func glob(base, pattern string) []string {
	matches, _ := filepath.Glob(filepath.Join(base, pattern))
	return slices.DeleteFunc(matches, func(m string) bool { return !toolkit.IsFolder(m) })
}

func huggingFace(hub string) []toolkit.Cache {
	var out []toolkit.Cache
	for prefix, kind := range map[string]string{"models--": "", "datasets--": " (資料集)", "spaces--": " (Space)"} {
		for _, path := range glob(hub, prefix+"*") {
			name := strings.ReplaceAll(strings.TrimPrefix(filepath.Base(path), prefix), "--", "/")
			out = append(out, toolkit.Cache{Title: name + kind, Path: path, Risk: core.RiskDownload, Parts: huggingFaceParts,
				Note: "Hugging Face，再次使用時會重新下載；需要申請的模型要仍有存取權限"})
		}
	}
	return out
}

// huggingFaceParts 除了模型的資料夾，也找出它放在跨模型共用區的檔案。
//
// huggingface_hub 1.32 起，大檔案存在 hub/blobs/<前綴>/<雜湊>，模型的 blobs 內只有符號連結；
// 旁邊的 <雜湊>.refs 每行記錄一個使用它的模型檔案。
func huggingFaceParts(_ context.Context, repo string) []core.Part {
	parts := []core.Part{{Path: repo}}
	hub := filepath.Dir(repo)
	store := filepath.Join(hub, "blobs")
	entries, err := os.ReadDir(filepath.Join(repo, "blobs"))
	if err != nil || !toolkit.Exists(filepath.Join(store, ".huggingface-shared-blobs")) {
		return parts
	}
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		link := filepath.Join(repo, "blobs", e.Name())
		blob, err := os.Readlink(link)
		if err != nil {
			continue
		}
		if !filepath.IsAbs(blob) {
			blob = filepath.Join(filepath.Dir(link), blob)
		}
		if !strings.EqualFold(filepath.Dir(filepath.Dir(blob)), store) {
			continue
		}
		data, err := os.ReadFile(blob + ".refs")
		if err != nil {
			continue // 不知道還有誰在用，保留
		}
		users, listed := uint32(0), false
		for _, ref := range strings.Fields(string(data)) {
			user := filepath.Join(hub, filepath.FromSlash(ref))
			if toolkit.Exists(user) {
				users++
				listed = listed || strings.EqualFold(user, link)
			}
		}
		if listed {
			parts = append(parts, core.Part{Path: blob, Users: users}, core.Part{Path: blob + ".refs", Users: users})
		}
	}
	return parts
}

func ollamaModels(root string) []toolkit.Cache {
	var out []toolkit.Cache
	for _, path := range glob(root, `manifests\*\*\*`) {
		namespace := filepath.Base(filepath.Dir(path))
		name := filepath.Base(path)
		if namespace != "library" {
			name = namespace + "/" + name
		}
		out = append(out, toolkit.Cache{Title: name, Path: path, Risk: core.RiskCaution,
			Note: "Ollama，可以重新下載；用 Modelfile 自己建立的則拿不回來",
			Parts: func(context.Context, string) []core.Part {
				return ollamaParts(root, path)
			}})
	}
	return out
}

func ollamaParts(root, model string) []core.Part {
	users := map[string]uint32{}
	var own []string
	for _, path := range glob(root, `manifests\*\*\*`) {
		digests, err := ollamaDigests(path)
		if err != nil {
			return nil // 無法確定共用關係，不列出
		}
		for _, d := range digests {
			users[d]++
		}
		if strings.EqualFold(path, model) {
			own = digests
		}
	}
	parts := []core.Part{{Path: model}}
	for _, d := range own {
		if blob := filepath.Join(root, "blobs", d); toolkit.Exists(blob) {
			parts = append(parts, core.Part{Path: blob, Users: users[d]})
		}
	}
	return parts
}

func ollamaDigests(model string) ([]string, error) {
	tags, err := os.ReadDir(model)
	if err != nil {
		return nil, err
	}
	type layer struct{ Digest string }
	var out []string
	for _, tag := range tags {
		data, err := os.ReadFile(filepath.Join(model, tag.Name()))
		if err != nil {
			return nil, err
		}
		var m struct {
			Config layer
			Layers []layer
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, err
		}
		for _, l := range append(m.Layers, m.Config) {
			name := strings.Replace(l.Digest, ":", "-", 1)
			if strings.HasPrefix(name, "sha256-") && filepath.Base(name) == name && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

func lmStudio(root string) []toolkit.Cache {
	var out []toolkit.Cache
	for _, path := range glob(root, `*\*`) {
		out = append(out, toolkit.Cache{Title: filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path), Path: path, Risk: core.RiskCaution,
			Note: "LM Studio，可以重新下載；自己放進去的模型則拿不回來"})
	}
	return out
}
