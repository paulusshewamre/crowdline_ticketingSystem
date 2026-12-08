package utils

import "testing"

func TestNormalizeOrigin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		input  string
		want   string
		wantOK bool
	}{
		{name: "standard http", input: "http://localhost:4200", want: "http://localhost:4200", wantOK: true},
		{name: "standard https", input: "https://app.daftech.et", want: "https://app.daftech.et", wantOK: true},
		{name: "uppercase scheme and host", input: "HTTPS://App.DAFTech.ET/", want: "https://app.daftech.et", wantOK: true},
		{name: "default http port 80 stripped", input: "http://localhost:80", want: "http://localhost", wantOK: true},
		{name: "default https port 443 stripped", input: "https://app.daftech.et:443", want: "https://app.daftech.et", wantOK: true},
		{name: "non-default port preserved", input: "http://localhost:4201", want: "http://localhost:4201", wantOK: true},
		{name: "http on 443 preserved", input: "http://app.daftech.et:443", want: "http://app.daftech.et:443", wantOK: true},
		{name: "https on 80 preserved", input: "https://app.daftech.et:80", want: "https://app.daftech.et:80", wantOK: true},
		{name: "ipv6 default port stripped", input: "https://[::1]:443", want: "https://[::1]", wantOK: true},
		{name: "ipv6 non-default port preserved", input: "http://[::1]:4200", want: "http://[::1]:4200", wantOK: true},
		{name: "rejects ftp", input: "ftp://app.daftech.et", wantOK: false},
		{name: "rejects path", input: "https://app.daftech.et/api", wantOK: false},
		{name: "rejects query", input: "https://app.daftech.et?x=1", wantOK: false},
		{name: "rejects fragment", input: "https://app.daftech.et#top", wantOK: false},
		{name: "rejects userinfo", input: "https://user@app.daftech.et", wantOK: false},
		{name: "rejects invalid port", input: "https://app.daftech.et:70000", wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := NormalizeOrigin(tc.input)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("NormalizeOrigin(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestExtractOriginFromReferer(t *testing.T) {
	t.Parallel()

	got, ok := ExtractOriginFromReferer("HTTPS://App.DAFTech.ET:443/events/123?tab=vip#top")
	if !ok || got != "https://app.daftech.et" {
		t.Fatalf("ExtractOriginFromReferer valid = (%q, %v)", got, ok)
	}

	for _, bad := range []string{"", "not-a-url", "ftp://app.daftech.et/file", "https://user:pass@app.daftech.et/home"} {
		if _, ok := ExtractOriginFromReferer(bad); ok {
			t.Fatalf("expected ExtractOriginFromReferer(%q) to fail", bad)
		}
	}
}
