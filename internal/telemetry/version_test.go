package telemetry

import "testing"

func TestShortVersionIsTheCommitAsGitShortensIt(t *testing.T) {
	defer func(v string) { Version = v }(Version)
	for version, want := range map[string]string{"7ab402c27eac9e3b53c8010622de410b7ac38447": "7ab402c", "dev": "dev"} {
		if Version = version; ShortVersion() != want {
			t.Errorf("ShortVersion of %s = %s, want %s", version, ShortVersion(), want)
		}
	}
}
