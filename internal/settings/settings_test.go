package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	defaults := Settings{Roots: []string{"home"}, RemoverID: "recycle"}
	f := NewFile(path, defaults)
	if s, err := f.Load(); err != nil || !reflect.DeepEqual(s, defaults) {
		t.Errorf("預設值：%+v, %v", s, err)
	}
	want := Settings{Roots: []string{"a", "b"}, RemoverID: "permanent"}
	if err := f.Save(want); err != nil {
		t.Fatal(err)
	}
	if s, err := f.Load(); err != nil || !reflect.DeepEqual(s, want) {
		t.Errorf("存取後：%+v, %v", s, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := f.Load(); err == nil || !reflect.DeepEqual(s, defaults) {
		t.Errorf("損毀時：%+v, %v", s, err)
	}
}
