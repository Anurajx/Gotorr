package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const singleFileTorrent = "d4:infod6:lengthi7e4:name5:alpha12:piece lengthi4e6:pieces0:ee"

func TestExtractLinksResolvesAndDeduplicatesURLs(t *testing.T) {
	body := []byte(`<a href="release.torrent">first</a><a href="release.torrent">duplicate</a><a href="https://mirror.test/next.torrent">next</a>`)

	links, err := extractLinks(body, "https://example.test/torrents/")
	if err != nil {
		t.Fatalf("extractLinks returned an error: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("got %d links, want 2", len(links))
	}
	if links[0].url != "https://example.test/torrents/release.torrent" || links[1].url != "https://mirror.test/next.torrent" {
		t.Fatalf("unexpected resolved links: %+v", links)
	}
}

func TestExtractUbuntuReleaseURLsSkipsAliasesAndPointDirectories(t *testing.T) {
	body := []byte(`<a href="24.04/">24.04</a><a href="26.10/">26.10</a><a href="24.04.1/">point release</a><a href="noble/">codename</a><a href="https://other.test/22.04/">other host</a>`)

	releases, err := extractUbuntuReleaseURLs(body, "https://releases.ubuntu.com/")
	if err != nil {
		t.Fatalf("extractUbuntuReleaseURLs returned an error: %v", err)
	}
	want := []string{"https://releases.ubuntu.com/26.10/", "https://releases.ubuntu.com/24.04/"}
	if !reflect.DeepEqual(releases, want) {
		t.Fatalf("got %v, want %v", releases, want)
	}
}

func TestResolveTorrentLinksParsesMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/alpha.torrent" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(singleFileTorrent))
	}))
	defer server.Close()

	results, errs := resolveTorrentLinks(
		context.Background(),
		server.Client(),
		"Fixture Catalog",
		"CC0 1.0",
		"alpha",
		[]torrentLink{{name: "alpha.torrent", url: server.URL + "/alpha.torrent"}},
	)
	if len(errs) != 0 {
		t.Fatalf("resolveTorrentLinks returned errors: %v", errs)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	got := results[0]
	if got.Name != "alpha" || got.PayloadSize != 7 || got.Source != "Fixture Catalog" || got.License != "CC0 1.0" {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestInternetArchiveLicenseAllowlist(t *testing.T) {
	if license, ok := isAllowedInternetArchiveLicense("https://creativecommons.org/licenses/by/4.0/"); !ok || license != "CC BY 4.0" {
		t.Fatalf("expected CC BY 4.0 to be allowlisted, got %q, %v", license, ok)
	}
	if _, ok := isAllowedInternetArchiveLicense("https://creativecommons.org/licenses/by-nc/4.0/"); ok {
		t.Fatal("non-commercial license should not be in the allowlist")
	}
}

func TestInternetArchiveQueryEscapesTermsAndIncludesLicenseFilters(t *testing.T) {
	target, err := internetArchiveQueryURL(`linux "iso"`)
	if err != nil {
		t.Fatalf("internetArchiveQueryURL returned an error: %v", err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("could not parse search URL: %v", err)
	}
	query := parsed.Query().Get("q")
	if !strings.Contains(query, `title:"linux"`) || !strings.Contains(query, `title:"\"iso\""`) {
		t.Fatalf("query terms were not safely encoded: %s", query)
	}
	if !strings.Contains(query, `licenseurl:"https://creativecommons.org/licenses/by/4.0/"`) {
		t.Fatalf("license allowlist missing from query: %s", query)
	}
}
