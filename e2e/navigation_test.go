//go:build e2e

package e2e

import (
	"fmt"
	"testing"
)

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

// The link that was followed may be swapped out, and either way a screen reader
// says nothing about the new content unless the focus moves to it.
func TestNavigationFocusesTheHeading(t *testing.T) {
	_, page, _, playlist := signedIn(t)
	must(t, goTo(page, "/"))

	for _, step := range []struct{ link, heading string }{
		{`.nav a[href="/playlists"]`, "Playlists"},
		// A link inside the content, which the swap removes.
		{fmt.Sprintf(`.playlists a[href="/playlists/%d"]`, playlist), ""},
		{".wordmark", "Catálogo"},
	} {
		must(t, page.Locator(step.link).Press("Enter"))
		_, err := page.WaitForFunction(
			`heading => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				document.activeElement.matches("h1") &&
				document.activeElement.textContent.trim() === heading`,
			step.heading)
		if err != nil {
			got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
			t.Fatalf("after %s the focus is on %v: %v", step.link, got, err)
		}
	}
}

func TestGoingBackFocusesTheHeading(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	must(t, page.Locator(`.nav a[href="/playlists"]`).Press("Enter"))
	must(t, page.Locator(`h1:text-is("Playlists")`).WaitFor())

	_, err := page.GoBack()
	must(t, err)
	_, err = page.WaitForFunction(`() => document.activeElement.matches("h1") &&
		document.activeElement.textContent.trim() === "Catálogo"`, nil)
	if err != nil {
		got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
		t.Fatalf("after Back the focus is on %v: %v", got, err)
	}
}
