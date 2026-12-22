//go:build e2e

package e2e

import "testing"

// The sidebar is not swapped when htmx changes pages, so the script has to move
// its highlight.
func TestSidebarMarksTheCurrentPage(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))

	for _, path := range []string{"/stats", "/playlists", "/"} {
		must(t, page.Locator(`.nav a[href="`+path+`"]`).Click())
		_, err := page.WaitForFunction(
			`path => location.pathname === path &&
				[...document.querySelectorAll('.nav a[aria-current="page"]')].map(a => a.getAttribute("href")).join() === path`,
			path)
		if err != nil {
			current, _ := page.Locator(`.nav a[aria-current="page"]`).AllTextContents()
			t.Fatalf("on %s the sidebar marks %v: %v", path, current, err)
		}
	}
}
