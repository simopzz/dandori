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
		case "/silent":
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

	get := func(path string, header http.Header) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header = header
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	get("/week?day=2026-11-03", nil)
	get("/runs/7", http.Header{"Hx-Request": {"true"}, "Hx-Request-Type": {"partial"}})
	get("/missing", nil)
	get("/silent", nil)
	go srv.Client().Get(srv.URL + "/held") //nolint:errcheck // answered only once the test ends
	<-arrived

	want := `1  GET /week?day=2026-11-03  -  200
2  GET /runs/7  partial  200
3  GET /missing  -  404
4  GET /silent  -  200
5  GET /held  -  open`
	if got := record.String(); got != want {
		t.Errorf("the record is\n%s\nwant\n%s", got, want)
	}
}
