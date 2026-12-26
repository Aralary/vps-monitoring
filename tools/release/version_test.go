package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/client/update"
)

func TestVersionsAgree(t *testing.T) {
	v := update.Version
	var a, b, c int
	if _, err := fmt.Sscanf(v, "%d.%d.%d", &a, &b, &c); err != nil {
		t.Fatal(err)
	}
	for name, expected := range map[string]string{
		"android/app/build.gradle.kts":  `versionName = "` + v + `"`,
		"gnome/vps-monitoring.spec":     "Version:        " + v,
		"gnome/extension/metadata.json": `"version-name": "` + v + `"`,
		"windows/VpsMonitor.csproj":     "<Version>" + v + "</Version>",
		"windows/installer.iss":         `#define BuildVersion "` + v + `"`,
		"windows/app.manifest":          `version="` + v + `.0"`,
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "apps", name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), expected) {
			t.Errorf("Check version in %s", name)
		}
		if name == "android/app/build.gradle.kts" && !strings.Contains(strings.NewReplacer("_", "", "\r", "").Replace(string(data)), fmt.Sprintf("versionCode = %d\n", a*1000000+b*1000+c)) {
			t.Error("Check Android versionCode")
		}
	}
}
