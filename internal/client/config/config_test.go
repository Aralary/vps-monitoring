package config_test

import (
	"encoding/json"
	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	a := domain.Server{ID: "a", Name: "Альфа", URL: "https://a.invalid/", Token: strings.Repeat("a", 43)}
	b := domain.Server{ID: "b", Name: "Бета", URL: "https://b.invalid", Token: strings.Repeat("b", 43)}
	parse := func(s ...domain.Server) bool {
		raw, _ := json.Marshal(map[string]any{"servers": s})
		got, err := config.Parse(strings.NewReader(string(raw)))
		return err == nil && len(got) == len(s) && !strings.HasSuffix(got[0].URL, "/")
	}
	if !parse(a, b) || parse(a, a) || parse() {
		t.Fatal("expected unique servers")
	}
	b.Token = a.Token
	if parse(a, b) {
		t.Fatal("shared token accepted")
	}
	for _, bad := range []string{"http://demo.invalid", "https://demo.invalid/path", "https://demo.invalid?", "https://user@demo.invalid", "https://demo.invalid#fragment", "https://demo.invalid:0", "https:///"} {
		a.URL = bad
		if parse(a) {
			t.Error("invalid endpoint accepted")
		}
	}
	for _, raw := range []string{"", `{"servers":[]}`, `{"private":true}`, strings.Repeat("x", config.MaxSize+1)} {
		if _, err := config.Parse(strings.NewReader(raw)); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe config diagnostics")
		}
	}
}
