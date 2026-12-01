package checks

import (
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// SupportPageCheck looks for a support or contact page. App Store Connect
// requires a Support URL for every app, and a site without one leaves
// users no way to reach the developer.
type SupportPageCheck struct{}

func (c SupportPageCheck) ID() string {
	return "support_page"
}

func (c SupportPageCheck) Title() string {
	return "Support page"
}

var (
	supportURLs = []string{
		"/support", "/help", "/contact",
		"/support.html", "/help.html", "/contact.html",
	}
	supportKeywords = []string{"support", "help", "contact"}
)

func (c SupportPageCheck) Run(ctx Context) (CheckResult, error) {
	found := ""

	// Probe the deployed site first, the same way legal_pages does: a
	// candidate counts only when the final answer is a real page (not a
	// catch-all shell) at a URL that still names it.
	var conclusive atomic.Int32
	var bases []string
	if ctx.Client != nil {
		bases = ctx.probeBaseURLs()
	}
	for _, baseURL := range bases {
		shell := ctx.catchAllFor(baseURL)
		accept := func(reqPath string, answer probeAnswer) bool {
			if !answer.conclusive() {
				return false
			}
			if answer.status < 200 || answer.status >= 300 {
				conclusive.Add(1)
				return false
			}
			if shell.serves(answer.digest(reqPath)) {
				return false
			}
			conclusive.Add(1)
			return !answer.redirected || redirectMentions(answer.url, supportKeywords...)
		}
		if p, ok := probeFirstHit(ctx, baseURL, supportURLs, accept); ok {
			found = p + " (via HTTP)"
			break
		}
	}

	// A support link on the homepage covers a help desk on another host.
	if found == "" {
		for _, page := range []string{ctx.PageHTMLStaging, ctx.PageHTMLProduction} {
			if link := supportLinkIn(page); link != "" {
				found = link + " (linked from the homepage)"
				break
			}
		}
	}

	if found != "" {
		return CheckResult{
			ID:       c.ID(),
			Title:    c.Title(),
			Severity: SeverityInfo,
			Passed:   true,
			Message:  "Found support page at " + found,
		}, nil
	}

	unverified := ""
	if ctx.urlConfigured() {
		switch {
		case len(bases) == 0:
			unverified = "unreachable"
		case conclusive.Load() == 0:
			unverified = "blocked or no conclusive answer"
		}
		if reason := ctx.siteUnverified(); unverified != "" && reason != "" {
			unverified = reason
		}
	}
	deployedMiss := ctx.urlConfigured() && unverified == ""

	if src := supportPageInSource(ctx.RootDir); src != "" {
		msg := "Found support page at " + src
		switch {
		case unverified != "":
			msg += " (not verified on the deployed site: " + unverified + ")"
		case deployedMiss:
			msg += " (from source; not at the URLs probed on the deployed site)"
		}
		return CheckResult{
			ID:       c.ID(),
			Title:    c.Title(),
			Severity: SeverityInfo,
			Passed:   true,
			Message:  msg,
		}, nil
	}

	if unverified != "" {
		return CheckResult{
			ID:           c.ID(),
			Title:        c.Title(),
			Severity:     SeverityWarn,
			Passed:       false,
			Inconclusive: true,
			Message:      "Could not verify a support page on the deployed site (" + unverified + "), and not found in source",
		}, nil
	}

	return CheckResult{
		ID:       c.ID(),
		Title:    c.Title(),
		Severity: SeverityWarn,
		Passed:   false,
		Message:  "Missing: support or contact page",
		Suggestions: []string{
			"Add a support page (e.g., /support); App Store Connect requires a Support URL",
		},
	}, nil
}

// supportLinkIn returns the href of the first support, help or contact link
// on a rendered page, or "". mailto: links don't count: App Store Connect
// wants a page URL.
func supportLinkIn(page string) string {
	if strings.TrimSpace(page) == "" {
		return ""
	}
	page = reHTMLComment.ReplaceAllString(page, "")
	for _, m := range legalAnchorRE.FindAllStringSubmatch(page, 2000) {
		href := strings.TrimSpace(m[1])
		lowerHref := strings.ToLower(href)
		if href == "" || strings.HasPrefix(lowerHref, "#") || strings.HasPrefix(lowerHref, "javascript:") || strings.HasPrefix(lowerHref, "mailto:") {
			continue
		}
		text := strings.ToLower(legalTagRE.ReplaceAllString(m[2], " "))
		for _, kw := range supportKeywords {
			if strings.Contains(lowerHref, kw) || strings.Contains(text, kw) {
				return href
			}
		}
	}
	return ""
}

// supportPageInSource returns the repo-relative path of a support, help or
// contact page file, or "".
func supportPageInSource(root string) string {
	names := []string{"support", "help", "contact", "contact-us"}
	exts := []string{
		".html", ".htm", ".php", ".md", ".mdx",
		".tsx", ".jsx", ".js", ".ts", ".vue", ".svelte",
		".erb", ".html.erb", ".blade.php", ".twig", ".njk", ".liquid", ".astro",
	}
	dirs := []string{
		"", "app", "src/app", "src/pages", "pages", "views", "resources/views",
		"templates", "content", "public", "static", "web", "www", "htdocs", "public_html",
		"src/routes",
	}
	for _, dir := range dirs {
		for _, name := range names {
			for _, ext := range exts {
				if regularFileExists(filepath.Join(root, dir, name+ext)) {
					return path.Join(dir, name+ext)
				}
				// Route directories: Next.js app router page.tsx, SvelteKit +page.svelte.
				for _, page := range []string{"page" + ext, "+page" + ext} {
					if regularFileExists(filepath.Join(root, dir, name, page)) {
						return path.Join(dir, name, page)
					}
				}
			}
		}
	}
	return ""
}
