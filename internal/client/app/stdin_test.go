package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/delivery/cli"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
)

func TestStdinMatchesFileRevision(t *testing.T) {
	// No trusted certificate here. Even a failed poll must carry the same
	// configuration revision on both desktop channels.
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("untrusted endpoint received a request")
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()
	token := strings.Repeat("x", 43)
	raw := `{"servers":[{"id":"a","name":"Demo","url":"` + server.URL + `","token":"` + token + `"}]}`
	raw += strings.Repeat(" ", config.MaxSize-len(raw)-2) + "\r\n"
	digest := sha256.Sum256([]byte(raw))
	path := filepath.Join(t.TempDir(), "synthetic.json")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-config", path, "-once"}, {"-config", "-", "-once"}, {"-config", "-", "-online", "a"},
	} {
		src := strings.NewReader(raw)
		var out bytes.Buffer
		if err := run(t.Context(), args, src, &out); err != nil {
			t.Fatal(err)
		}
		if (args[1] == "-" && src.Len() != 0) || (args[1] == path && src.Len() != len(raw)) {
			t.Fatal("incorrect input source")
		}
		var frame struct {
			Status   domain.Status
			Revision string
		}
		if json.Unmarshal(out.Bytes(), &frame) != nil || frame.Status != domain.TLS || frame.Revision != hex.EncodeToString(digest[:16]) {
			t.Fatal("unexpected response or revision")
		}
		if strings.Contains(out.String(), token) || strings.Contains(out.String(), server.URL) {
			t.Fatal("private input echoed")
		}
	}
}

func TestStdinRejectsInvalidOrOversizedInput(t *testing.T) {
	const profile = `{"servers":[{"id":"a","name":"Demo","url":"https://demo.invalid","token":"`
	raw := profile + strings.Repeat("x", 43) + `"}]}`
	for _, input := range []string{"", "private", raw + "{}", raw + strings.Repeat(" ", config.MaxSize)} {
		var out bytes.Buffer
		src := strings.NewReader(input)
		if err := run(t.Context(), []string{"-config", "-", "-once"}, src, &out); err != config.ErrConfig || out.Len() != 0 {
			t.Fatal("invalid input should fail privately")
		}
		if len(input)-src.Len() > config.MaxSize+1 {
			t.Fatal("stdin read exceeded the file limit")
		}
	}
}

func TestStdinModeSelection(t *testing.T) {
	src := strings.NewReader("private")
	for _, args := range [][]string{
		{"-demo", "-config", "-"}, {"-new-token", "unused", "-config", "-"},
		{"-config", "-", "-online", "a", "-once"},
	} {
		if err := run(t.Context(), args, src, io.Discard); err != cli.ErrUsage {
			t.Fatal("conflicting flags accepted")
		}
	}
	if err := run(t.Context(), []string{"-demo", "-once"}, src, io.Discard); err != nil || src.Len() != len("private") {
		t.Fatal("unrelated modes should leave stdin unread")
	}
}
