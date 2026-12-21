package platform

import "testing"

func TestEnv(t *testing.T) {
	t.Setenv("LIBKEY_TEST_ENV", "value")
	if got := Env("LIBKEY_TEST_ENV", "default"); got != "value" {
		t.Fatalf("want value, got %q", got)
	}
	if got := Env("LIBKEY_TEST_ENV_UNSET", "default"); got != "default" {
		t.Fatalf("want default, got %q", got)
	}
}
