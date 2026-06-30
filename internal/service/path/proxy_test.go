package path_test

import (
	"testing"

	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/config"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/service/path"
)

func TestPath_MatchesOpenlistProxy(t *testing.T) {
	cfg := &config.Config{
		Emby: &config.Emby{
			Host:            "http://127.0.0.1:8096",
			MountPath:       "/wevdav",
			LocalMediaRoots: []string{"/data/local"},
		},
		Path: &config.Path{Emby2Openlist: []string{"/webdav:/"}},
	}
	config.C = cfg
	if err := cfg.Path.Init(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Emby.Init(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		path string
		want bool
	}{
		{"/wevdav/电影/a.mp4", true},
		{"/webdav/电影/a.mp4", true},
		{"/data/local/movie.mp4", false},
		{"/other/library/a.mp4", false},
		// 兄弟目录前缀不应被误匹配（边界对齐）
		{"/wevdavextra/a.mp4", false},
		{"/webdav-backup/a.mp4", false},
		// 前缀本身命中（等于挂载根）
		{"/wevdav", true},
	}
	for _, tt := range tests {
		got := cfg.Path.MatchesOpenlistProxy(tt.path)
		if got != tt.want {
			t.Errorf("MatchesOpenlistProxy(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}

	// IsLocalMediaPath 同样需要按路径段边界匹配
	localTests := []struct {
		path string
		want bool
	}{
		{"/data/local/movie.mp4", true},
		{"/data/local", true},
		{"/data/local-cloud/movie.mp4", false}, // 兄弟目录不应判定为本地
		{"/data/localcache/movie.mp4", false},
	}
	for _, tt := range localTests {
		got := cfg.Emby.IsLocalMediaPath(tt.path)
		if got != tt.want {
			t.Errorf("IsLocalMediaPath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestNeedsOpenlistProxy(t *testing.T) {
	config.C = &config.Config{
		Emby: &config.Emby{
			Host:            "http://127.0.0.1:8096",
			MountPath:       "/wevdav",
			LocalMediaRoots: []string{"/data/local"},
		},
		Path: &config.Path{Emby2Openlist: []string{"/webdav:/"}},
	}
	if err := config.C.Path.Init(); err != nil {
		t.Fatal(err)
	}
	if err := config.C.Emby.Init(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		path string
		want bool
	}{
		{"/wevdav/电影/a.mp4", true},
		{"/webdav/电影/a.mp4", true},
		{"/data/local/a.mp4", false},
		{"https://example.com/a.mp4", false},
		{"/other/a.mp4", false},
	}
	for _, tt := range tests {
		got := path.NeedsOpenlistProxy(tt.path)
		if got != tt.want {
			t.Errorf("NeedsOpenlistProxy(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}
