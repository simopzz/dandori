package apptest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheRequestRecordListsEachRequestInTheOrderItArrived(t *testing.T) {
	var record requests
	held := make(chan struct{})
	arrived := make(chan struct{})
	srv := httptest.NewServer(record.record(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/held":
			close(arrived)
			<-held
		default:
			w.Write([]byte("ok"))
		}
	})))
	defer srv.Close()
	defer close(held)

	get := func(path string, header ...string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	get("/week?day=2026-11-03")
	get("/runs/7", "HX-Request", "true", "HX-Request-Type", "partial")
	get("/missing")
	go srv.Client().Get(srv.URL + "/held") //nolint:errcheck // answered only once the test ends
	<-arrived

	want := `1  GET /week?day=2026-11-03  -  200
2  GET /runs/7  partial  200
3  GET /missing  -  404
4  GET /held  -  open`
	if got := record.String(); got != want {
		t.Errorf("the record is\n%s\nwant\n%s", got, want)
	}
}

func TestATraceIsNamedForItsTestAndNumberedFromItsSecond(t *testing.T) {
	var names traceNames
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
