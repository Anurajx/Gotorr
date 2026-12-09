package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	torrentfile "Gotorr/src"
	xhtml "golang.org/x/net/html"
)

const (
	debianTorrentsURL = "https://cdimage.debian.org/debian-cd/current/amd64/bt-cd/"
	ubuntuReleasesURL = "https://releases.ubuntu.com/"
	fedoraTorrentsURL = "https://fedoraproject.org/torrents/45/"
	archiveSearchURL  = "https://archive.org/advancedsearch.php"
	maxTorrentResults = 20
)

type TorrentSearchResult struct {
	Name        string
	Source      string
	License     string
	TorrentURL  string
	PayloadSize int64
}

type torrentLink struct {
	name    string
	url     string
	license string
}

type sourceSearch func(context.Context, string, *http.Client) ([]TorrentSearchResult, []error)

type catalogSource struct {
	name   string
	search sourceSearch
}

type searchOutcome struct {
	results []TorrentSearchResult
	errors  []string
}

var catalogSources = []catalogSource{
	{name: "Debian", search: searchDebian},
	{name: "Ubuntu", search: searchUbuntu},
	{name: "Fedora", search: searchFedora},
	{name: "Internet Archive", search: searchInternetArchive},
}

var internetArchiveLicenses = map[string]string{
	"http://creativecommons.org/publicdomain/zero/1.0/":  "CC0 1.0",
	"https://creativecommons.org/publicdomain/zero/1.0/": "CC0 1.0",
	"http://creativecommons.org/publicdomain/mark/1.0/":  "Public domain",
	"https://creativecommons.org/publicdomain/mark/1.0/": "Public domain",
	"http://creativecommons.org/licenses/by/3.0/":        "CC BY 3.0",
	"https://creativecommons.org/licenses/by/3.0/":       "CC BY 3.0",
	"http://creativecommons.org/licenses/by/4.0/":        "CC BY 4.0",
	"https://creativecommons.org/licenses/by/4.0/":       "CC BY 4.0",
	"http://creativecommons.org/licenses/by-sa/3.0/":     "CC BY-SA 3.0",
	"https://creativecommons.org/licenses/by-sa/3.0/":    "CC BY-SA 3.0",
	"http://creativecommons.org/licenses/by-sa/4.0/":     "CC BY-SA 4.0",
	"https://creativecommons.org/licenses/by-sa/4.0/":    "CC BY-SA 4.0",
}

var ubuntuReleaseDir = regexp.MustCompile(`^/\d{2}\.\d{2}/?$`)

func searchTorrentCatalogs(ctx context.Context, query string) searchOutcome {
	client := &http.Client{Timeout: 15 * time.Second}
	outcomes := make(chan searchOutcome, len(catalogSources))
	var wg sync.WaitGroup

	for _, source := range catalogSources {
		wg.Add(1)
		go func(source catalogSource) {
			defer wg.Done()
			results, errs := source.search(ctx, query, client)
			outcome := searchOutcome{results: results}
			for _, err := range errs {
				outcome.errors = append(outcome.errors, fmt.Sprintf("%s: %v", source.name, err))
			}
			outcomes <- outcome
		}(source)
	}

	wg.Wait()
	close(outcomes)

	var combined searchOutcome
	seen := make(map[string]struct{})
	for outcome := range outcomes {
		combined.errors = append(combined.errors, outcome.errors...)
		for _, result := range outcome.results {
			if _, exists := seen[result.TorrentURL]; exists {
				continue
			}
			seen[result.TorrentURL] = struct{}{}
			combined.results = append(combined.results, result)
		}
	}
	sort.Slice(combined.results, func(i, j int) bool {
		if combined.results[i].Source == combined.results[j].Source {
			return strings.ToLower(combined.results[i].Name) < strings.ToLower(combined.results[j].Name)
		}
		return combined.results[i].Source < combined.results[j].Source
	})
	return combined
}

func searchDebian(ctx context.Context, query string, client *http.Client) ([]TorrentSearchResult, []error) {
	links, err := fetchTorrentLinks(ctx, client, debianTorrentsURL, "debian.org")
	if err != nil {
		return nil, []error{err}
	}
	if len(links) == 0 {
		return nil, []error{errors.New("official listing contains no .torrent files")}
	}
	return resolveTorrentLinks(ctx, client, "Debian", "Official Debian release media", query, links)
}

func searchUbuntu(ctx context.Context, query string, client *http.Client) ([]TorrentSearchResult, []error) {
	body, err := fetchURL(ctx, client, ubuntuReleasesURL, 2<<20)
	if err != nil {
		return nil, []error{err}
	}
	releases, err := extractUbuntuReleaseURLs(body, ubuntuReleasesURL)
	if err != nil {
		return nil, []error{err}
	}
	if len(releases) == 0 {
		return nil, []error{errors.New("official listing contains no release directories")}
	}

	type releaseOutcome struct {
		release string
		links   []torrentLink
		err     error
	}
	outcomes := make(chan releaseOutcome, len(releases))
	semaphore := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for _, release := range releases {
		wg.Add(1)
		go func(release string) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				outcomes <- releaseOutcome{release: release, err: ctx.Err()}
				return
			}
			links, err := fetchTorrentLinks(ctx, client, release, "ubuntu.com")
			if err != nil {
				outcomes <- releaseOutcome{release: release, err: err}
				return
			}
			outcomes <- releaseOutcome{release: release, links: links}
		}(release)
	}
	wg.Wait()
	close(outcomes)

	var completed []releaseOutcome
	var errs []error
	for outcome := range outcomes {
		completed = append(completed, outcome)
	}
	sort.Slice(completed, func(i, j int) bool { return completed[i].release > completed[j].release })

	var links []torrentLink
	for _, outcome := range completed {
		if outcome.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", outcome.release, outcome.err))
			continue
		}
		links = append(links, outcome.links...)
	}
	if len(links) == 0 {
		if len(errs) == 0 {
			errs = append(errs, errors.New("no .torrent files found in official release directories"))
		}
		return nil, errs
	}
	results, linkErrors := resolveTorrentLinks(ctx, client, "Ubuntu", "Official Ubuntu release media", query, links)
	return results, append(errs, linkErrors...)
}

func searchFedora(ctx context.Context, query string, client *http.Client) ([]TorrentSearchResult, []error) {
	links, err := fetchTorrentLinks(ctx, client, fedoraTorrentsURL, "fedoraproject.org")
	if err != nil {
		return nil, []error{err}
	}
	if len(links) == 0 {
		return nil, []error{errors.New("official listing contains no .torrent files")}
	}
	return resolveTorrentLinks(ctx, client, "Fedora", "Official Fedora release media", query, links)
}

func searchInternetArchive(ctx context.Context, query string, client *http.Client) ([]TorrentSearchResult, []error) {
	searchURL, err := internetArchiveQueryURL(query)
	if err != nil {
		return nil, []error{err}
	}
	body, err := fetchURL(ctx, client, searchURL, 4<<20)
	if err != nil {
		return nil, []error{err}
	}

	var response struct {
		Response struct {
			Docs []struct {
				Identifier string `json:"identifier"`
				Title      string `json:"title"`
				LicenseURL string `json:"licenseurl"`
			} `json:"docs"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, []error{fmt.Errorf("decode search response: %w", err)}
	}

	var links []torrentLink
	var errs []error
	for _, doc := range response.Response.Docs {
		license, allowed := internetArchiveLicenses[strings.ToLower(doc.LicenseURL)]
		if !allowed {
			continue
		}
		metadataURL := "https://archive.org/metadata/" + url.PathEscape(doc.Identifier)
		metadataBody, err := fetchURL(ctx, client, metadataURL, 4<<20)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s metadata: %w", doc.Identifier, err))
			continue
		}

		var metadata struct {
			Metadata struct {
				LicenseURL string `json:"licenseurl"`
			} `json:"metadata"`
			Files []struct {
				Name   string `json:"name"`
				Format string `json:"format"`
			} `json:"files"`
		}
		if err := json.Unmarshal(metadataBody, &metadata); err != nil {
			errs = append(errs, fmt.Errorf("%s metadata: %w", doc.Identifier, err))
			continue
		}
		actualLicense := strings.ToLower(metadata.Metadata.LicenseURL)
		if actualLicense != strings.ToLower(doc.LicenseURL) {
			continue
		}
		for _, file := range metadata.Files {
			if file.Format != "Archive BitTorrent" && !strings.HasSuffix(strings.ToLower(file.Name), ".torrent") {
				continue
			}
			fileURL := "https://archive.org/download/" + url.PathEscape(doc.Identifier) + "/" + url.PathEscape(file.Name)
			links = append(links, torrentLink{
				name:    doc.Title + " " + file.Name,
				url:     fileURL,
				license: license,
			})
			break
		}
		if len(links) >= maxTorrentResults {
			break
		}
	}

	results, linkErrors := resolveTorrentLinks(ctx, client, "Internet Archive", "Allowlisted open-license metadata", "", links)
	return results, append(errs, linkErrors...)
}

func fetchTorrentLinks(ctx context.Context, client *http.Client, listingURL, domain string) ([]torrentLink, error) {
	body, err := fetchURL(ctx, client, listingURL, 4<<20)
	if err != nil {
		return nil, err
	}
	links, err := extractLinks(body, listingURL)
	if err != nil {
		return nil, err
	}

	var filtered []torrentLink
	for _, link := range links {
		parsed, err := url.Parse(link.url)
		if err != nil {
			continue
		}
		if parsed.Scheme != "https" || path.Ext(strings.ToLower(parsed.Path)) != ".torrent" || !hostInDomain(parsed.Hostname(), domain) {
			continue
		}
		filtered = append(filtered, link)
	}
	return filtered, nil
}

func resolveTorrentLinks(ctx context.Context, client *http.Client, source, license, query string, links []torrentLink) ([]TorrentSearchResult, []error) {
	var results []TorrentSearchResult
	var errs []error
	for _, link := range links {
		if !matchesQuery(query, link.name) {
			continue
		}
		if len(results) >= maxTorrentResults {
			break
		}
		body, err := fetchURL(ctx, client, link.url, 8<<20)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", link.name, err))
			continue
		}
		parsed, err := torrentfile.ParseTorrent(bytes.NewReader(body))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: parse torrent: %w", link.name, err))
			continue
		}
		if !matchesQuery(query, parsed.Name+" "+link.name) {
			continue
		}

		resultLicense := link.license
		if resultLicense == "" {
			resultLicense = license
		}
		results = append(results, TorrentSearchResult{
			Name:        parsed.Name,
			Source:      source,
			License:     resultLicense,
			TorrentURL:  link.url,
			PayloadSize: parsed.Length,
		})
	}
	return results, errs
}

func extractLinks(body []byte, baseURL string) ([]torrentLink, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse listing URL: %w", err)
	}
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse catalog listing: %w", err)
	}

	seen := make(map[string]struct{})
	var links []torrentLink
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key != "href" {
					continue
				}
				reference, err := url.Parse(stdhtml.UnescapeString(strings.TrimSpace(attr.Val)))
				if err != nil {
					continue
				}
				resolved := base.ResolveReference(reference)
				if _, exists := seen[resolved.String()]; exists {
					continue
				}
				seen[resolved.String()] = struct{}{}
				links = append(links, torrentLink{name: path.Base(resolved.Path), url: resolved.String()})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return links, nil
}

func extractUbuntuReleaseURLs(body []byte, baseURL string) ([]string, error) {
	links, err := extractLinks(body, baseURL)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse Ubuntu catalog URL: %w", err)
	}
	unique := make(map[string]struct{})
	var releases []string
	for _, link := range links {
		parsed, err := url.Parse(link.url)
		if err != nil || !hostInDomain(parsed.Hostname(), "ubuntu.com") || !ubuntuReleaseDir.MatchString(parsed.Path) {
			continue
		}
		release := base.ResolveReference(&url.URL{Path: strings.TrimPrefix(parsed.Path, "/")}).String()
		if _, exists := unique[release]; exists {
			continue
		}
		unique[release] = struct{}{}
		releases = append(releases, release)
	}
	sort.Slice(releases, func(i, j int) bool { return releases[i] > releases[j] })
	return releases, nil
}

func internetArchiveQueryURL(query string) (string, error) {
	terms := strings.Fields(query)
	if len(terms) == 0 {
		return "", errors.New("search query is empty")
	}
	fields := []string{"title", "description", "subject"}
	var termQueries []string
	for _, term := range terms {
		escaped := escapeSolrTerm(term)
		var alternatives []string
		for _, field := range fields {
			alternatives = append(alternatives, field+`:"`+escaped+`"`)
		}
		termQueries = append(termQueries, "("+strings.Join(alternatives, " OR ")+")")
	}

	licenseTerms := make([]string, 0, len(internetArchiveLicenses))
	for licenseURL := range internetArchiveLicenses {
		licenseTerms = append(licenseTerms, `licenseurl:"`+licenseURL+`"`)
	}
	sort.Strings(licenseTerms)
	queryString := strings.Join(termQueries, " AND ") + " AND (" + strings.Join(licenseTerms, " OR ") + ")"

	values := url.Values{
		"q":      {queryString},
		"fl[]":   {"identifier", "title", "licenseurl"},
		"rows":   {"30"},
		"page":   {"1"},
		"output": {"json"},
	}
	return archiveSearchURL + "?" + values.Encode(), nil
}

func escapeSolrTerm(term string) string {
	var b strings.Builder
	for _, r := range term {
		if strings.ContainsRune(`+-&|!(){}[]^"~*?:\/`, r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func matchesQuery(query, haystack string) bool {
	haystack = strings.ToLower(haystack)
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func hostInDomain(host, domain string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func fetchURL(ctx context.Context, client *http.Client, target string, maxBytes int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("User-Agent", "Gotorr/0.1 (curated torrent search)")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", target, err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("request %s returned HTTP %d", target, response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response from %s: %w", target, err)
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("response from %s exceeded %s bytes", target, strconv.FormatInt(maxBytes, 10))
	}
	return body, nil
}

func isAllowedInternetArchiveLicense(licenseURL string) (string, bool) {
	license, ok := internetArchiveLicenses[strings.ToLower(strings.TrimSpace(licenseURL))]
	return license, ok
}
