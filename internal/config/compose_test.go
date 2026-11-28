package config

import (
	"os"
	"regexp"
	"testing"
	"time"
)

func TestComposeStopGracePeriod(t *testing.T) {
	setRequired(t)
	t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	// The signal cancels the worker while HTTP drains, even though runServer
	// joins the worker afterward. Allow for the mail job's 30-second timeout,
	// outbox's 5-second settlement, and 5 seconds of margin for either path.
	const mailBudget = 30*time.Second + 5*time.Second
	want := max(cfg.ShutdownTimeout, mailBudget) + 5*time.Second

	serverBlock := regexp.MustCompile(`(?m)^  server:\n((?:^    [^\n]*\n|^[ \t]*\n)*)`)
	stopGrace := regexp.MustCompile(`(?m)^    stop_grace_period:[ \t]*([^\s#]+)`)
	for _, variant := range []string{"standard", "tunnel"} {
		t.Run(variant, func(t *testing.T) {
			body, err := os.ReadFile("../../deploy/" + variant + "/compose.yaml")
			if err != nil {
				t.Fatal(err)
			}
			server := serverBlock.FindStringSubmatch(string(body))
			if server == nil {
				t.Fatal("Compose file has no server service")
			}
			matches := stopGrace.FindAllStringSubmatch(server[1], -1)
			if len(matches) != 1 {
				t.Fatalf("server has %d stop_grace_period settings, want exactly one", len(matches))
			}
			got, err := time.ParseDuration(matches[0][1])
			if err != nil {
				t.Fatalf("parse stop_grace_period: %v", err)
			}
			if got < want {
				t.Errorf("stop_grace_period = %v, want at least %v", got, want)
			}
		})
	}
}
