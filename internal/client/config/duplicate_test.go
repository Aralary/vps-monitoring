package config_test

import (
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/client/config"
)

func TestClientRejectsAmbiguousCredentials(t *testing.T) {
	token := strings.Repeat("a", 43)
	row := `{"id":"a","name":"Demo","url":"https://first.invalid","token":"` + token + `"`
	for _, raw := range []string{
		`{"servers":[` + row + `}],"servers":[{"url":"https://second.invalid"}]}`,
		`{"servers":[` + row + `}],"Server\u0073":[{"url":"https://second.invalid"}]}`,
		`{"servers":[` + row + `,"URL":"https://second.invalid"}]}`,
		`{"servers":[` + row + `,"to\u212aen":"` + strings.Repeat("b", 43) + `"}]}`,
	} {
		if _, err := config.Parse(strings.NewReader(raw)); err != config.ErrConfig {
			t.Fatal("ambiguous credentials should be rejected with a generic error")
		}
	}
}
