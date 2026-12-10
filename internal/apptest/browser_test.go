package apptest

import "testing"

func TestATraceIsNamedForItsTestAndNumberedFromItsSecond(t *testing.T) {
	var names playwrightTraceNames
	for _, tc := range []struct{ test, want string }{
		{"TestBrowserToday/signed_in", "TestBrowserToday_signed_in"},
		{"TestBrowserToday/signed_in", "TestBrowserToday_signed_in-2"},
		{"TestBrowserRun", "TestBrowserRun"},
		{"TestBrowserToday/signed_in", "TestBrowserToday_signed_in-3"},
	} {
		if got := names.next(tc.test); got != tc.want {
			t.Errorf("the trace of %s is %s, want %s", tc.test, got, tc.want)
		}
	}
}
