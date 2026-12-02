package terraform

import "testing"

func TestTheRemoteSourceOfAModuleCall(t *testing.T) {
	for source, want := range map[string]RemoteSource{
		"git::https://git.example.invalid/kumo/infra.git//infra/modules/dns?ref=v1.4.0": {"https://git.example.invalid/kumo/infra.git", "infra/modules/dns", "v1.4.0"},
		"git::https://git.example.invalid/kumo/dns.git?ref=main":                        {"https://git.example.invalid/kumo/dns.git", "", "main"},
		"git::ssh://git@git.example.invalid/kumo/infra.git//modules/a":                  {"ssh://git@git.example.invalid/kumo/infra.git", "modules/a", ""},
	} {
		if got, ok := RemoteSourceOf(source); !ok || got != want {
			t.Errorf("%s: %+v", source, got)
		}
	}
	for _, source := range []string{"../../modules/dns", "registry.example.invalid/a/b/c", "git::"} {
		if _, ok := RemoteSourceOf(source); ok {
			t.Errorf("%s is not fetched with git::", source)
		}
	}
}
