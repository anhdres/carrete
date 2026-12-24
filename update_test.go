package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.1.0", "1.0.0", true}, {"1.10.0", "1.9.2", true}, {"2.0", "1.9.9", true}, {"1.0.1", "1.0.0", true},
		{"1.0.0", "1.0.0", false}, {"1.0", "1.0.0", false}, {"1.0.9", "1.1.0", false},
		{"", "1.0.0", false}, {"2.0.0-beta", "1.0.0", false}, {"1.2.3.4", "1.0.0", false}, {"-2", "1.0.0", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestNewVersion(t *testing.T) {
	code, body := 200, ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	for _, c := range []struct {
		code       int
		body, want string
	}{
		{200, `{"tag_name":"v99.0.1"}`, "99.0.1"},
		{200, `{"tag_name":"v` + version + `"}`, ""},
		{200, `<html>sign in to the hotel wifi</html>`, ""},
		{403, `{"message":"rate limit"}`, ""},
	} {
		code, body = c.code, c.body
		if got := newVersion(s.URL); got != c.want {
			t.Errorf("%d %s: %q", c.code, c.body, got)
		}
	}
	s.Close()
	if got := newVersion(s.URL); got != "" {
		t.Errorf("without a connection: %q", got)
	}
}

// If one of these is forgotten, a new release announces itself for ever.
func TestVersionIsTheSameEverywhere(t *testing.T) {
	for file, want := range map[string][]string{
		"winres/winres.json":   {`"version":"` + version + `.0"`, `"file_version":"` + version + `.0"`, `"product_version":"` + version + `.0"`, `"FileVersion":"` + version + `"`, `"ProductVersion":"` + version + `"`},
		"tools/macapp/main.go": {"<key>CFBundleShortVersionString</key><string>" + version + "</string>"},
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(b), w) {
				t.Errorf("%s does not have %s", file, w)
			}
		}
	}
}
