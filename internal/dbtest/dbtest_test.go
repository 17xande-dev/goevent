package dbtest

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRequireDBFlags(t *testing.T) {
	const helper = "DBTEST_REQUIRE_FLAG_HELPER"
	if os.Getenv(helper) == "1" {
		EmptyPool(t)
		t.Fatal("EmptyPool returned unexpectedly")
	}

	// Fatal and Skip both exit the current test goroutine, so the child test
	// reports which actually happened without making this test skip.
	for _, tc := range []struct {
		name, required, legacy, databaseURL string
		exitCode                            int
		want                                string
	}{
		{name: "unset", want: "--- SKIP: TestRequireDBFlags"},
		{name: "required", required: "1", exitCode: 1, want: "TEST_DATABASE_URL not set, and TEST_REQUIRE_DB=1"},
		{name: "deprecated alias", legacy: "1", exitCode: 1, want: "TEST_DATABASE_URL not set, and REQUIRE_DB is set"},
		{name: "legacy nonempty", legacy: "0", exitCode: 1, want: "TEST_DATABASE_URL not set, and REQUIRE_DB is set"},
		{name: "invalid flag", required: "0", databaseURL: "invalid-fixture-dsn", exitCode: 1, want: "TEST_REQUIRE_DB must be 1 or unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRequireDBFlags$", "-test.v")
			cmd.Env = append(cmd.Environ(), helper+"=1", "TEST_DATABASE_URL="+tc.databaseURL,
				"TEST_REQUIRE_DB="+tc.required, "REQUIRE_DB="+tc.legacy)
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exitCode || !strings.Contains(string(output), tc.want) {
				t.Errorf("want child exit %d and %q; got %v\n%s", tc.exitCode, tc.want, err, output)
			}
		})
	}
}
