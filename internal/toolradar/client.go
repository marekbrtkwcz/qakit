package toolradar

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultNPMBaseURL    = "https://registry.npmjs.org"
	defaultPyPIBaseURL   = "https://pypi.org/pypi"
	defaultMavenBaseURL  = "https://repo1.maven.org/maven2"
	defaultNuGetBaseURL  = "https://api.nuget.org/v3-flatcontainer"
	defaultGitHubBaseURL = "https://api.github.com"
	defaultOSVBaseURL    = "https://api.osv.dev"
	defaultConcurrency   = 6
	maxNotesChars        = 600
)

// Client queries npm, PyPI, Maven Central, NuGet, GitHub Releases, and optionally OSV.dev.
type Client struct {
	HTTPClient    *http.Client
	NPMBaseURL    string
	PyPIBaseURL   string
	MavenBaseURL  string
	NuGetBaseURL  string
	GitHubBaseURL string
	OSVBaseURL    string
	GitHubToken   string
	Concurrency   int
	FetchNotes    bool
	CheckSecurity bool
}

// NewClient constructs a Client with sensible defaults.
func NewClient(timeout time.Duration, githubToken string, fetchNotes bool) *Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		HTTPClient:    &http.Client{Timeout: timeout},
		NPMBaseURL:    defaultNPMBaseURL,
		PyPIBaseURL:   defaultPyPIBaseURL,
		MavenBaseURL:  defaultMavenBaseURL,
		NuGetBaseURL:  defaultNuGetBaseURL,
		GitHubBaseURL: defaultGitHubBaseURL,
		OSVBaseURL:    defaultOSVBaseURL,
		GitHubToken:   strings.TrimSpace(githubToken),
		Concurrency:   defaultConcurrency,
		FetchNotes:    fetchNotes,
	}
}

// CheckAll inspects every target concurrently and returns a sorted Report.
func (c *Client) CheckAll(ctx context.Context, targets []Target) Report {
	conc := c.Concurrency
	if conc <= 0 {
		conc = defaultConcurrency
	}
	sem := make(chan struct{}, conc)
	results := make([]Result, len(targets))

	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, target Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = c.CheckOne(ctx, target)
		}(i, t)
	}
	wg.Wait()

	if c.CheckSecurity {
		c.checkOSVBatch(ctx, results)
	}

	sort.Slice(results, func(i, j int) bool {
		ri, rj := severityRank(results[i].Severity), severityRank(results[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return results[i].Target.Name < results[j].Target.Name
	})

	rep := Report{
		GeneratedAt: time.Now().UTC(),
		Results:     results,
	}
	rep.Summary.Total = len(results)
	for _, r := range results {
		switch r.Severity {
		case SeverityMajor:
			rep.Summary.Major++
		case SeverityMinor:
			rep.Summary.Minor++
		case SeverityPatch:
			rep.Summary.Patch++
		case SeverityUpToDate:
			rep.Summary.UpToDate++
		case SeverityUnpinned:
			rep.Summary.Unpinned++
		case SeverityError:
			rep.Summary.Errors++
		}
		if len(r.Vulnerabilities) > 0 {
			rep.Summary.Vulnerable++
		}
		if r.Deprecated != "" || r.Archived {
			rep.Summary.Deprecated++
		}
	}
	return rep
}

// CheckOne checks a single Target against its upstream registry.
func (c *Client) CheckOne(ctx context.Context, t Target) Result {
	res := Result{Target: t}

	var err error
	switch t.Source {
	case SourceNPM:
		var deprecated string
		res.Latest, deprecated, err = c.fetchNPMLatest(ctx, t.Name)
		res.Deprecated = deprecated
		if err == nil && t.Repo != "" {
			res.ReleaseURL = fmt.Sprintf("https://github.com/%s/releases", t.Repo)
		} else if err == nil {
			res.ReleaseURL = fmt.Sprintf("https://www.npmjs.com/package/%s", t.Name)
		}
	case SourcePyPI:
		res.Latest, err = c.fetchPyPILatest(ctx, t.Name)
		if err == nil && t.Repo != "" {
			res.ReleaseURL = fmt.Sprintf("https://github.com/%s/releases", t.Repo)
		} else if err == nil {
			res.ReleaseURL = fmt.Sprintf("https://pypi.org/project/%s/#history", t.Name)
		}
	case SourceMaven:
		res.Latest, err = c.fetchMavenLatest(ctx, t.Name)
		if err == nil && t.Repo != "" {
			res.ReleaseURL = fmt.Sprintf("https://github.com/%s/releases", t.Repo)
		} else if err == nil {
			if g, a, ok := strings.Cut(t.Name, ":"); ok {
				res.ReleaseURL = fmt.Sprintf("https://central.sonatype.com/artifact/%s/%s", g, a)
			}
		}
	case SourceNuGet:
		res.Latest, err = c.fetchNuGetLatest(ctx, t.Name)
		if err == nil && t.Repo != "" {
			res.ReleaseURL = fmt.Sprintf("https://github.com/%s/releases", t.Repo)
		} else if err == nil {
			res.ReleaseURL = fmt.Sprintf("https://www.nuget.org/packages/%s", t.Name)
		}
	case SourceGitHub:
		var rel githubRelease
		rel, err = c.fetchGitHubLatest(ctx, t.Repo)
		if err == nil {
			res.Latest = normalizeVersion(rel.TagName)
			res.ReleaseURL = rel.HTMLURL
			res.PublishedAt = shortDate(rel.PublishedAt)
			if c.FetchNotes {
				res.ReleaseNotes = trimNotes(rel.Body)
			}
			res.Archived = c.fetchGitHubArchived(ctx, t.Repo)
		}
	default:
		err = fmt.Errorf("unsupported source %q", t.Source)
	}

	if err != nil {
		res.Severity = SeverityError
		res.Error = err.Error()
		return res
	}

	if c.CheckSecurity && t.Source != SourceGitHub && t.Repo != "" {
		res.Archived = c.fetchGitHubArchived(ctx, t.Repo)
	}

	res.Severity = ClassifyBump(t.Current, res.Latest)

	// When --notes is enabled for npm/PyPI packages that have a known GitHub
	// repo and an available upgrade, fetch the latest GitHub release summary.
	if c.FetchNotes && t.Source != SourceGitHub && t.Repo != "" &&
		(res.Severity == SeverityMajor || res.Severity == SeverityMinor || res.Severity == SeverityPatch) {
		if rel, ghErr := c.fetchGitHubLatest(ctx, t.Repo); ghErr == nil {
			if rel.HTMLURL != "" {
				res.ReleaseURL = rel.HTMLURL
			}
			res.PublishedAt = shortDate(rel.PublishedAt)
			res.ReleaseNotes = trimNotes(rel.Body)
		}
	}

	return res
}

func (c *Client) fetchNPMLatest(ctx context.Context, pkg string) (string, string, error) {
	base := strings.TrimRight(c.NPMBaseURL, "/")
	if base == "" {
		base = defaultNPMBaseURL
	}
	// Scoped packages like @playwright/test must escape "/" as "%2f" for
	// some proxies, while registry.npmjs.org accepts both; PathEscape on the
	// package name keeps URLs valid for scoped and unscoped packages alike.
	endpoint := fmt.Sprintf("%s/%s/latest", base, url.PathEscape(pkg))
	var payload struct {
		Version    string `json:"version"`
		Deprecated string `json:"deprecated"`
	}
	if err := c.getJSON(ctx, endpoint, nil, &payload); err != nil {
		return "", "", err
	}
	if payload.Version == "" {
		return "", "", fmt.Errorf("npm response missing version for %s", pkg)
	}
	return normalizeVersion(payload.Version), strings.TrimSpace(payload.Deprecated), nil
}

func (c *Client) fetchPyPILatest(ctx context.Context, pkg string) (string, error) {
	base := strings.TrimRight(c.PyPIBaseURL, "/")
	if base == "" {
		base = defaultPyPIBaseURL
	}
	endpoint := fmt.Sprintf("%s/%s/json", base, url.PathEscape(pkg))
	var payload struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := c.getJSON(ctx, endpoint, nil, &payload); err != nil {
		return "", err
	}
	if payload.Info.Version == "" {
		return "", fmt.Errorf("pypi response missing version for %s", pkg)
	}
	return normalizeVersion(payload.Info.Version), nil
}

func (c *Client) fetchMavenLatest(ctx context.Context, coord string) (string, error) {
	groupID, artifactID, ok := strings.Cut(coord, ":")
	if !ok || strings.TrimSpace(groupID) == "" || strings.TrimSpace(artifactID) == "" {
		return "", fmt.Errorf("invalid maven coordinate %q (expected groupId:artifactId)", coord)
	}
	base := strings.TrimRight(c.MavenBaseURL, "/")
	if base == "" {
		base = defaultMavenBaseURL
	}
	groupParts := strings.Split(strings.TrimSpace(groupID), ".")
	for i, part := range groupParts {
		groupParts[i] = url.PathEscape(part)
	}
	endpoint := fmt.Sprintf("%s/%s/%s/maven-metadata.xml", base, strings.Join(groupParts, "/"), url.PathEscape(strings.TrimSpace(artifactID)))
	var meta struct {
		Versioning struct {
			Latest   string   `xml:"latest"`
			Release  string   `xml:"release"`
			Versions []string `xml:"versions>version"`
		} `xml:"versioning"`
	}
	if err := c.getXML(ctx, endpoint, &meta); err != nil {
		return "", err
	}
	// Prefer latest stable release (without prerelease suffix like -M1, -RC1, -alpha).
	if v := strings.TrimSpace(meta.Versioning.Release); v != "" && !isPrerelease(v) {
		return normalizeVersion(v), nil
	}
	for i := len(meta.Versioning.Versions) - 1; i >= 0; i-- {
		v := strings.TrimSpace(meta.Versioning.Versions[i])
		if v != "" && !isPrerelease(v) {
			return normalizeVersion(v), nil
		}
	}
	for _, fallback := range []string{meta.Versioning.Release, meta.Versioning.Latest} {
		if v := strings.TrimSpace(fallback); v != "" {
			return normalizeVersion(v), nil
		}
	}
	if len(meta.Versioning.Versions) > 0 {
		if v := strings.TrimSpace(meta.Versioning.Versions[len(meta.Versioning.Versions)-1]); v != "" {
			return normalizeVersion(v), nil
		}
	}
	return "", fmt.Errorf("maven metadata missing version for %s", coord)
}

func (c *Client) fetchNuGetLatest(ctx context.Context, pkg string) (string, error) {
	base := strings.TrimRight(c.NuGetBaseURL, "/")
	if base == "" {
		base = defaultNuGetBaseURL
	}
	endpoint := fmt.Sprintf("%s/%s/index.json", base, url.PathEscape(strings.ToLower(strings.TrimSpace(pkg))))
	var payload struct {
		Versions []string `json:"versions"`
	}
	if err := c.getJSON(ctx, endpoint, nil, &payload); err != nil {
		return "", err
	}
	if len(payload.Versions) == 0 {
		return "", fmt.Errorf("nuget response missing versions for %s", pkg)
	}
	for i := len(payload.Versions) - 1; i >= 0; i-- {
		v := strings.TrimSpace(payload.Versions[i])
		if v != "" && !isPrerelease(v) {
			return normalizeVersion(v), nil
		}
	}
	return normalizeVersion(payload.Versions[len(payload.Versions)-1]), nil
}

func isPrerelease(v string) bool {
	return strings.Contains(v, "-")
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
}

func (c *Client) fetchGitHubLatest(ctx context.Context, repo string) (githubRelease, error) {
	if strings.TrimSpace(repo) == "" {
		return githubRelease{}, fmt.Errorf("missing github repo")
	}
	base := strings.TrimRight(c.GitHubBaseURL, "/")
	if base == "" {
		base = defaultGitHubBaseURL
	}
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", base, repo)
	headers := map[string]string{
		"Accept": "application/vnd.github+json",
	}
	if c.GitHubToken != "" {
		headers["Authorization"] = "Bearer " + c.GitHubToken
	}
	var rel githubRelease
	if err := c.getJSON(ctx, endpoint, headers, &rel); err != nil {
		return githubRelease{}, err
	}
	if rel.TagName == "" {
		return githubRelease{}, fmt.Errorf("github release missing tag_name for %s", repo)
	}
	return rel, nil
}

func (c *Client) fetchGitHubArchived(ctx context.Context, repo string) bool {
	if strings.TrimSpace(repo) == "" {
		return false
	}
	base := strings.TrimRight(c.GitHubBaseURL, "/")
	if base == "" {
		base = defaultGitHubBaseURL
	}
	endpoint := fmt.Sprintf("%s/repos/%s", base, repo)
	headers := map[string]string{
		"Accept": "application/vnd.github+json",
	}
	if c.GitHubToken != "" {
		headers["Authorization"] = "Bearer " + c.GitHubToken
	}
	var meta struct {
		Archived bool `json:"archived"`
	}
	if err := c.getJSON(ctx, endpoint, headers, &meta); err != nil {
		return false
	}
	return meta.Archived
}

// checkOSVBatch queries OSV.dev's keyless /v1/querybatch endpoint in a single
// HTTP round-trip for all pinned npm and PyPI packages in results.
func (c *Client) checkOSVBatch(ctx context.Context, results []Result) {
	type osvPkg struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	}
	type osvQuery struct {
		Package osvPkg `json:"package"`
		Version string `json:"version"`
	}
	type osvBatchReq struct {
		Queries []osvQuery `json:"queries"`
	}
	type osvBatchResp struct {
		Results []struct {
			Vulns []struct {
				ID      string `json:"id"`
				Summary string `json:"summary"`
			} `json:"vulns"`
		} `json:"results"`
	}

	var queries []osvQuery
	var indices []int
	for i, r := range results {
		ver := normalizeVersion(r.Target.Current)
		if ver == "" {
			continue
		}
		var eco string
		switch r.Target.Source {
		case SourceNPM:
			eco = "npm"
		case SourcePyPI:
			eco = "PyPI"
		case SourceMaven:
			eco = "Maven"
		case SourceNuGet:
			eco = "NuGet"
		default:
			continue
		}
		queries = append(queries, osvQuery{
			Package: osvPkg{Name: r.Target.Name, Ecosystem: eco},
			Version: ver,
		})
		indices = append(indices, i)
	}
	if len(queries) == 0 {
		return
	}

	body, err := json.Marshal(osvBatchReq{Queries: queries})
	if err != nil {
		return
	}
	base := strings.TrimRight(c.OSVBaseURL, "/")
	if base == "" {
		base = defaultOSVBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/querybatch", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "qakit-toolradar")

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	var parsed osvBatchResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&parsed); err != nil {
		return
	}
	for qIdx, item := range parsed.Results {
		if qIdx >= len(indices) || len(item.Vulns) == 0 {
			continue
		}
		resIdx := indices[qIdx]
		for _, v := range item.Vulns {
			if strings.TrimSpace(v.ID) == "" {
				continue
			}
			results[resIdx].Vulnerabilities = append(results[resIdx].Vulnerabilities, Vulnerability{
				ID:      v.ID,
				Summary: strings.TrimSpace(v.Summary),
				URL:     "https://osv.dev/vulnerability/" + v.ID,
			})
		}
	}
}

func (c *Client) getJSON(ctx context.Context, endpoint string, headers map[string]string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "qakit-toolradar")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(dst)
}

func (c *Client) getXML(ctx context.Context, endpoint string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "qakit-toolradar")

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return xml.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dst)
}

var semverExtract = regexp.MustCompile(`(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// normalizeVersion strips range operators (^, ~, >=, v, tag prefixes like
// "bun-v" or "cli-v") and returns a plain dotted version like "1.66.0".
func normalizeVersion(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	m := semverExtract.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	major := m[1]
	minor := m[2]
	if minor == "" {
		minor = "0"
	}
	patch := m[3]
	if patch == "" {
		patch = "0"
	}
	return fmt.Sprintf("%s.%s.%s", major, minor, patch)
}

func parseSemver(v string) (major, minor, patch int, ok bool) {
	m := semverExtract.FindStringSubmatch(v)
	if m == nil {
		return 0, 0, 0, false
	}
	var err error
	major, err = strconv.Atoi(m[1])
	if err != nil {
		return 0, 0, 0, false
	}
	if m[2] != "" {
		minor, err = strconv.Atoi(m[2])
		if err != nil {
			return 0, 0, 0, false
		}
	}
	if m[3] != "" {
		patch, err = strconv.Atoi(m[3])
		if err != nil {
			return 0, 0, 0, false
		}
	}
	return major, minor, patch, true
}

func compareSemver(a, b string) int {
	aMaj, aMin, aPat, aOK := parseSemver(a)
	bMaj, bMin, bPat, bOK := parseSemver(b)
	if !aOK || !bOK {
		return 0
	}
	if aMaj != bMaj {
		if aMaj < bMaj {
			return -1
		}
		return 1
	}
	if aMin != bMin {
		if aMin < bMin {
			return -1
		}
		return 1
	}
	if aPat != bPat {
		if aPat < bPat {
			return -1
		}
		return 1
	}
	return 0
}

// ClassifyBump compares current against latest and returns the upgrade severity.
func ClassifyBump(current, latest string) Severity {
	if strings.TrimSpace(current) == "" {
		return SeverityUnpinned
	}
	cMaj, cMin, cPat, cOK := parseSemver(current)
	lMaj, lMin, lPat, lOK := parseSemver(latest)
	if !cOK || !lOK {
		return SeverityUnpinned
	}
	if lMaj > cMaj {
		return SeverityMajor
	}
	if lMaj < cMaj {
		return SeverityUpToDate
	}
	if lMin > cMin {
		return SeverityMinor
	}
	if lMin < cMin {
		return SeverityUpToDate
	}
	if lPat > cPat {
		return SeverityPatch
	}
	return SeverityUpToDate
}

func severityRank(s Severity) int {
	switch s {
	case SeverityMajor:
		return 0
	case SeverityMinor:
		return 1
	case SeverityPatch:
		return 2
	case SeverityUnpinned:
		return 3
	case SeverityError:
		return 4
	default:
		return 5
	}
}

func shortDate(iso string) string {
	if len(iso) >= 10 {
		return iso[:10]
	}
	return iso
}

func trimNotes(body string) string {
	s := strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if s == "" {
		return ""
	}
	if len(s) <= maxNotesChars {
		return s
	}
	return strings.TrimSpace(s[:maxNotesChars]) + "\n..."
}
