package xray

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
)

const testServer = "[::1]:65535"

// Reuse the test binary as a synthetic CLI. No Xray installation or network
// listener is required. Any unexpected invocation fails without echoing args.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "api" {
		if !slices.Equal(os.Args[1:], []string{"api", "statsgetallonlineusers", "--server=" + testServer}) ||
			os.Getenv("XRAY_TEST_SECRET") != "" {
			fmt.Fprintln(os.Stderr, "synthetic private diagnostic")
			os.Exit(1)
		}
		fmt.Println(`{"users":["user>>>first>>>online"]}`)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAccountsCommand(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_TEST_SECRET", "synthetic")
	aliases := map[string]string{"first": "Луна"}
	read, err := NewAccounts(binary, testServer, true, aliases)
	if err != nil {
		t.Fatal(err)
	}
	clear(aliases)
	o, err := read(t.Context())
	if err != nil || o.Count() != 1 || !slices.Equal(o.Aliases, []string{"Луна"}) {
		t.Fatal("synthetic CLI sample unavailable")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := read(ctx); err != errAccounts {
		t.Error("canceled command should fail with a generic error")
	}

	failed, err := NewAccounts(binary, "[::1]:1", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := failed(t.Context()); err != errAccounts {
		t.Error("failed command should discard diagnostics and arguments")
	}
}

func TestAccountsRequireConfirmationAndLocalServer(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if read, err := NewAccounts(binary, testServer, false, nil); read != nil || err != nil {
		t.Error("unconfirmed statistics should be disabled")
	}
	for _, tc := range []struct {
		path, server string
		confirmed    bool
	}{
		{"xray", testServer, true}, {"", testServer, true}, {binary, "", true},
		{binary, "localhost:65535", true}, {binary, "[::]:65535", false},
	} {
		if read, err := NewAccounts(tc.path, tc.server, tc.confirmed, nil); read != nil || err == nil {
			t.Error("invalid command settings accepted")
		}
	}
}

func TestOnlineResponse(t *testing.T) {
	for _, response := range []string{`{}`, `{"users":[]}`} {
		o, err := parseOnline([]byte(response), nil)
		if err != nil || o.Count() != 0 || o.Aliases == nil {
			t.Error("empty sample should yield a zero and an empty list")
		}
	}
	o, err := parseOnline([]byte(`{"users":[
		"user>>>first>>>online","user>>>second>>>online","user>>>first>>>online",
		"user>>>third>>>online","user>>>third>>>online"
	]}`), map[string]string{"first": "Луна", "second": "Клён"})
	if err != nil || o.Count() != 3 || o.UnlabeledCount != 1 || !slices.Equal(o.Aliases, []string{"Клён", "Луна"}) {
		t.Error("expected unique accounts, sorted aliases and one unlabeled entry")
	}

	o, err = parseOnline([]byte(`{"users":["user>>>first>>>online","user>>>second>>>online"]}`), map[string]string{"first": "second"})
	if err != nil || len(o.Aliases) != 0 || o.UnlabeledCount != 2 {
		t.Error("identifier collision must not reveal an unlabeled account")
	}
}

func TestRejectUnknownOrPartialResponses(t *testing.T) {
	for _, response := range []string{
		"", `[]`, `null`, `{"users":null}`, `{"Users":[]}`, `{"users":[null]}`, `{"users":[{}]}`,
		`{"users":[], "users":[]}`, `{"users":[], "other":[]}`, `{"other":[]}`, `{} {}`, `{} garbage`,
		`{"users":["user>>>first>>>online","private"]}`, `{"users":["user>>>>>>online"]}`,
		`{"users":["user>>>first>>>traffic>>>uplink"]}`, `{"users":["user>>>a>>>b>>>online"]}`,
		`{"users":["user>>>a\u0000>>>online"]}`, `{"users":["user>>>\ud800>>>online"]}`,
	} {
		o, err := parseOnline([]byte(response), nil)
		if err != errAccounts || o.Count() != 0 {
			t.Error("unknown response should produce an empty result and a generic error")
		}
	}
}

func TestOutputLimit(t *testing.T) {
	var out limitedOutput
	if _, err := out.Write(bytes.Repeat([]byte(" "), maxOutput)); err != nil {
		t.Fatal("output at limit rejected")
	}
	if _, err := out.Write([]byte("x")); err != errAccounts || out.data.Len() != maxOutput {
		t.Error("additional writes must fail and leave the bounded buffer intact")
	}
}
