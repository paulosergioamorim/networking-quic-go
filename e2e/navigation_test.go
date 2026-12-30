//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"

	"github.com/mxschmitt/playwright-go"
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

// On a phone the sections would push the page wider than the screen.
func TestNarrowScreensPutTheNavigationInAMenu(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, page.SetViewportSize(375, 667))
	must(t, goTo(page, "/"))

	menu := page.Locator(`button:has-text("Menu")`)
	link := page.Locator(`.nav a[href="/playlists"]`)
	logout := page.Locator(".logout button")
	for _, hidden := range []bool{true, false} {
		for name, l := range map[string]playwright.Locator{"Playlists": link, "Sair": logout} {
			visible, err := l.IsVisible()
			must(t, err)
			if visible == hidden {
				t.Fatalf("%s visible = %v with the menu closed = %v", name, visible, hidden)
			}
		}
		if hidden {
			must(t, menu.Click())
		}
	}

	// htmx swaps the content alone, so nothing else would close the menu.
	must(t, link.Click())
	must(t, page.Locator(`h1:text-is("Playlists")`).WaitFor())
	if err := link.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateHidden}); err != nil {
		t.Fatalf("the menu stayed open over the next page: %v", err)
	}

	width, err := page.Evaluate(`document.documentElement.scrollWidth`)
	must(t, err)
	if width != 375 {
		t.Errorf("page is %v px wide on a 375 px screen", width)
	}
	height, err := page.Locator(".sidebar").Evaluate(`bar => bar.offsetHeight`, nil)
	must(t, err)
	if height.(int) > 100 {
		t.Errorf("the top bar is %v px tall", height)
	}

	// With room for it the sidebar is all there, and there is no menu to open.
	must(t, page.SetViewportSize(1280, 720))
	for name, want := range map[string]bool{"Menu": false, "Playlists": true, "Sair": true} {
		l := map[string]playwright.Locator{"Menu": menu, "Playlists": link, "Sair": logout}[name]
		visible, err := l.IsVisible()
		must(t, err)
		if visible != want {
			t.Errorf("on a wide screen %s visible = %v, want %v", name, visible, want)
		}
	}
}

func TestTracksFitANarrowScreen(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "Heartlands Day 2a, a rather long title", Artist: "Red Dead Redemption 2 Soundtracks", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	must(t, err)
	must(t, servertest.Playlists(st).AddSong(ctx, userID, playlist, song))
	must(t, page.SetViewportSize(375, 667))

	for _, path := range []string{"/", fmt.Sprintf("/playlists/%d", playlist)} {
		must(t, goTo(page, path))
		fits, err := page.Evaluate(`() => ({
			page: document.documentElement.scrollWidth,
			title: document.querySelector("tbody .track-title").offsetWidth,
			outside: [...document.querySelectorAll("tbody button:not(dialog *)")]
				.filter((button) => button.getBoundingClientRect().right > innerWidth).length,
		})`)
		must(t, err)
		got := fits.(map[string]any)
		if got["page"] != 375 || got["outside"] != 0 || got["title"].(int) < 150 {
			t.Errorf("%s on a 375 px screen: page %v px wide, title %v px, %v buttons off screen",
				path, got["page"], got["title"], got["outside"])
		}
	}
}

// Without the header on screen, each figure has to say what it is.
func TestAdminTablesKeepTheirLabelsOnANarrowScreen(t *testing.T) {
	st, page, userID, _ := signedIn(t)
	ctx := context.Background()
	must(t, servertest.Accounts(st).SetAdmin(ctx, "ana", true))
	must(t, connections.NewService(st.DB()).AddSample(ctx, connections.Sample{Time: time.Now(), UserID: userID, ConnID: "0123456789abcdef", BytesSent: 123456789}))
	must(t, page.SetViewportSize(375, 667))
	must(t, goTo(page, "/admin/stats"))

	// What a screen reader gets includes the text the stylesheet adds.
	row, err := page.GetByRole("table", playwright.PageGetByRoleOptions{Name: "Histórico de amostras"}).
		Locator("tbody").AriaSnapshot()
	must(t, err)
	for _, label := range []string{"Horário", "Usuário", "Conexão", "RTT", "Bytes enviados", "Bytes recebidos", "Pacotes perdidos"} {
		if !strings.Contains(row, label) {
			t.Errorf("no figure is labelled %q on a 375 px screen:\n%s", label, row)
		}
	}
	width, err := page.Evaluate(`document.documentElement.scrollWidth`)
	must(t, err)
	if width != 375 {
		t.Errorf("page is %v px wide on a 375 px screen", width)
	}
}

// Some phones are barely 300 px wide, and the bar itself never leaves the
// screen: it is what is inside that can.
func TestPlayBarControlsFitANarrowScreen(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, page.SetViewportSize(305, 600))
	must(t, goTo(page, "/"))

	outside, err := page.Evaluate(`() => [...document.querySelectorAll(".playbar :is(button, input, .time)")]
		.filter((el) => el.checkVisibility() && el.getBoundingClientRect().right > innerWidth)
		.map((el) => el.className)`)
	must(t, err)
	if len(outside.([]any)) != 0 {
		t.Errorf("past the edge of a 305 px screen: %q", outside)
	}
}

func TestStatisticsRefreshByThemselves(t *testing.T) {
	st, page, userID, _ := signedIn(t)
	ctx := context.Background()
	must(t, servertest.Accounts(st).SetAdmin(ctx, "ana", true))

	// This server is on TCP, so /stats shows no figures to watch change.
	must(t, goTo(page, "/stats"))
	_, err := page.ExpectResponse("**/stats", func() error { return nil })
	must(t, err)

	must(t, goTo(page, "/admin/stats"))
	must(t, page.GetByText("Nenhuma amostra gravada").WaitFor())
	must(t, connections.NewService(st.DB()).AddSample(ctx, connections.Sample{Time: time.Now(), UserID: userID, ConnID: "ABCDEFGH"}))
	must(t, page.GetByRole("table", playwright.PageGetByRoleOptions{Name: "Histórico de amostras"}).GetByText("ABCDEFGH").WaitFor())
}
