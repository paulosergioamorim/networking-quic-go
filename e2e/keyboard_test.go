//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestPlaySongWithKeyboard(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	// With no playlists a row has nothing else to focus, so the play button has to
	// be in the tab order before the row is.
	must(t, servertest.Playlists(st).Delete(ctx, userID, playlist))
	audio := silentWAV(30)
	_, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "first", Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
	must(t, err)
	must(t, goTo(page, "/"))

	focused := false
	for range 30 {
		must(t, page.Keyboard().Press("Tab"))
		on, err := page.Evaluate(`() => document.activeElement.matches(".play")`)
		must(t, err)
		if focused = on.(bool); focused {
			break
		}
	}
	if !focused {
		t.Fatal("Tab never reached the play button")
	}

	must(t, page.Keyboard().Press("Enter"))
	_, err = page.WaitForFunction(`() => !document.querySelector("#player").paused`, nil)
	must(t, err)
}

func TestReorderPlaylistWithKeyboard(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		must(t, err)
		must(t, servertest.Playlists(st).AddSong(ctx, userID, playlist, song))
	}
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	button := func(name string) playwright.Locator {
		return page.Locator(`button[aria-label="` + name + `"]`)
	}

	press := func(name, want string) {
		t.Helper()
		must(t, button(name).Press("Enter", playwright.LocatorPressOptions{Timeout: playwright.Float(5000)}))
		_, err := page.WaitForFunction(
			`want => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				[...document.querySelectorAll(".track-title")].map(e => e.textContent).join("") === want`,
			want)
		must(t, err)
		songs, _, err := servertest.Playlists(st).Page(ctx, userID, playlist, -1, 10)
		must(t, err)
		var got string
		for _, song := range songs {
			got += song.Title
		}
		if got != want {
			t.Fatalf("after %s: stored %q, want %q", name, got, want)
		}
	}
	press("Descer a", "bac")
	press("Subir c", "bca")

	for _, name := range []string{"Subir b", "Descer a"} {
		if disabled, err := button(name).IsDisabled(); err != nil || !disabled {
			t.Errorf("%s at the end of the list: disabled %v, err %v; want true", name, disabled, err)
		}
	}
}

func TestFocusFollowsTheMovedTrack(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		must(t, err)
		must(t, servertest.Playlists(st).AddSong(ctx, userID, playlist, song))
	}
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	must(t, page.Locator(`button[aria-label="Subir c"]`).Focus())

	enter := func(wantTitles, wantFocus string) {
		t.Helper()
		must(t, page.Keyboard().Press("Enter"))
		_, err := page.WaitForFunction(
			`([titles, focus]) => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				[...document.querySelectorAll(".track-title")].map(e => e.textContent).join("") === titles &&
				document.activeElement.getAttribute("aria-label") === focus`,
			[]string{wantTitles, wantFocus})
		if err != nil {
			got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
			t.Fatalf("want order %s with focus on %q, focus is on %v: %v", wantTitles, wantFocus, got, err)
		}
	}
	enter("acb", "Subir c")
	// At the top there is no further up, so the other button takes the focus.
	enter("cab", "Descer c")
}

func TestFocusStaysInTheListAfterRemoving(t *testing.T) {
	st, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		must(t, err)
		must(t, servertest.Playlists(st).AddSong(ctx, userID, playlist, song))
	}
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	must(t, page.Locator(`button[aria-label="Remover b"]`).Focus())

	for _, want := range []string{
		"Remover c",        // the track that took its place
		"Remover a",        // the last one was removed, so the one before
		"Nome da playlist", // nothing left in the list: the heading
	} {
		must(t, page.Keyboard().Press("Enter"))
		waitForFocus(t, page, want)
	}
}

// waitForFocus waits for htmx to settle with the focus on the element named label.
func waitForFocus(t *testing.T, page playwright.Page, label string) {
	t.Helper()
	_, err := page.WaitForFunction(
		`label => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
			document.activeElement.getAttribute("aria-label") === label`,
		label)
	if err != nil {
		got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
		t.Fatalf("want focus on %q, it is on %v: %v", label, got, err)
	}
}

func TestRenameKeepsTheFocus(t *testing.T) {
	_, page, _, playlist := signedIn(t)
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	title := page.Locator("h1 input")
	must(t, title.Fill("metal"))
	must(t, title.Press("Enter"))
	_, err := page.WaitForFunction(`() => document.querySelector("h1 input").defaultValue === "metal"`, nil)
	must(t, err)
	waitForFocus(t, page, "Nome da playlist")
}

func TestDeletingAPlaylistFocusesTheHeading(t *testing.T) {
	_, page, _, playlist := signedIn(t)
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	must(t, page.Locator(".delete-playlist").Press("Enter"))
	must(t, page.GetByRole("dialog").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Apagar playlist"}).Press("Enter"))
	_, err := page.WaitForFunction(`() => document.activeElement.matches("h1") &&
		document.activeElement.textContent.trim() === "Playlists"`, nil)
	if err != nil {
		got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
		t.Fatalf("after deleting the focus is on %v: %v", got, err)
	}
}

// The field goes away with the modal, so the focus goes back to what opened it.
func TestCreatingAPlaylistKeepsTheFocus(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/playlists"))
	openNewPlaylist(t, page)
	name := page.Locator(".new-playlist input")
	must(t, name.Fill("metal"))
	must(t, name.Press("Enter"))
	must(t, page.Locator(`.playlists a:text-is("metal")`).WaitFor())
	_, err := page.WaitForFunction(`() => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
		document.activeElement.matches("[commandfor=new-playlist][command=show-modal]")`, nil)
	if err != nil {
		got, _ := page.Evaluate(`document.activeElement.outerHTML.slice(0, 80)`)
		t.Fatalf("after creating the focus is on %v: %v", got, err)
	}
}

func TestSkipLinkJumpsToTheContent(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/playlists"))

	must(t, page.Keyboard().Press("Tab"))
	first, err := page.Evaluate(`document.activeElement.textContent`)
	must(t, err)
	if first != "Pular para o conteúdo" {
		t.Fatalf("first Tab stop is %q, want the skip link", first)
	}
	must(t, page.Keyboard().Press("Enter"))
	must(t, page.Keyboard().Press("Tab"))
	inContent, err := page.Evaluate(`!!document.activeElement.closest("#content")`)
	must(t, err)
	if inContent != true {
		t.Error("Tab after the skip link did not land in the content")
	}
}

// WCAG 1.4.11 asks 3:1 between the boundary of a field and what surrounds it.
func TestFieldBordersAreVisible(t *testing.T) {
	_, page, _, _ := signedIn(t)
	for _, tt := range []struct{ path, field string }{
		{"/", `.upload input[name="title"]`},
		{"/playlists", ".new-playlist input"},
		{"/login", ".gate-form input"},
	} {
		if tt.path == "/login" {
			must(t, page.Context().ClearCookies())
		}
		must(t, goTo(page, tt.path))
		ratio, err := page.Locator(tt.field).First().Evaluate(`field => {
			const luminance = color => color.match(/[\d.]+/g).slice(0, 3)
				.map(c => c / 255)
				.map(c => c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
				.reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0);
			const opaque = color => !/rgba\(.*, 0\)$/.test(color);
			let around = field.parentElement;
			while (!opaque(getComputedStyle(around).backgroundColor)) around = around.parentElement;
			const border = getComputedStyle(field).borderTopColor;
			if (!opaque(border)) return 1;
			const [low, high] = [border, getComputedStyle(around).backgroundColor].map(luminance).sort((a, b) => a - b);
			return (high + 0.05) / (low + 0.05);
		}`, nil)
		must(t, err)
		// A whole ratio, such as 1, comes back as an int.
		got, err := strconv.ParseFloat(fmt.Sprint(ratio), 64)
		must(t, err)
		if got < 3 {
			t.Errorf("%s on %s: border contrast %.2f, want at least 3", tt.field, tt.path, got)
		}
	}
}

// A touch screen has no hover to reveal the button with.
func TestPlayButtonShowsOnTouchScreens(t *testing.T) {
	st, page, _, _ := signedIn(t)
	_, _, err := servertest.Songs(st).Add(context.Background(), songs.Song{Title: "a", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	must(t, err)

	phone, err := page.Context().Browser().NewPage(playwright.BrowserNewPageOptions{
		IgnoreHttpsErrors: playwright.Bool(true),
		HasTouch:          playwright.Bool(true),
		IsMobile:          playwright.Bool(true),
	})
	must(t, err)
	cookies, err := page.Context().Cookies()
	must(t, err)
	for _, c := range cookies {
		must(t, phone.Context().AddCookies([]playwright.OptionalCookie{c.ToOptionalCookie()}))
	}
	must(t, goTo(phone, page.URL()))

	opacity, err := phone.Locator("tbody .play").Evaluate(`button => getComputedStyle(button).opacity`, nil)
	must(t, err)
	if opacity != "1" {
		t.Errorf("play button opacity on a touch screen: %v, want 1", opacity)
	}
}
