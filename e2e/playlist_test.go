//go:build e2e

// Package e2e drives the site in a real browser. It needs Playwright's Chromium:
//
//	go run github.com/mxschmitt/playwright-go/cmd/playwright@v0.6401.0 install chromium
//	go test -tags e2e ./e2e
package e2e

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestDragTrack(t *testing.T) {
	ctx := context.Background()
	db, page, userID, playlist := signedIn(t)
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(db).AddSong(ctx, userID, playlist, song); err != nil {
			t.Fatal(err)
		}
	}

	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	// Lost if the page reloads or the player is replaced.
	_, err := page.Evaluate(`document.querySelector("#player").dataset.mark = "kept"`)
	must(t, err)

	handles := page.Locator(".drag-handle")
	titles := page.Locator(".track-title")
	drag := func(from, to int) {
		t.Helper()
		_, err := page.ExpectResponse("**/move", func() error {
			return handles.Nth(from).DragTo(page.Locator("tbody tr").Nth(to))
		})
		must(t, err)
	}
	wantTitles := func(step string, want ...string) {
		t.Helper()
		// The swap follows the response, so give the page a moment to settle.
		_, err := page.WaitForFunction(
			`want => !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				[...document.querySelectorAll(".track-title")].map(e => e.textContent).join() === want`,
			strings.Join(want, ","))
		if err != nil {
			got, _ := titles.AllTextContents()
			t.Fatalf("%s: got %v, want %v", step, got, want)
		}
		songs, _, err := servertest.Playlists(db).Page(ctx, userID, playlist, -1, 10)
		must(t, err)
		var stored []string
		for _, song := range songs {
			stored = append(stored, song.Title)
		}
		if !slices.Equal(stored, want) {
			t.Fatalf("%s: stored %v, want %v", step, stored, want)
		}
	}
	mark := func() any {
		t.Helper()
		v, err := page.Evaluate(`document.querySelector("#player").dataset.mark`)
		must(t, err)
		return v
	}

	drag(0, 2)
	wantTitles("first to last", "b", "c", "a")
	// A second drag only works if the swapped-in list is sortable too.
	drag(2, 0)
	wantTitles("last to first", "a", "b", "c")
	if got := mark(); got != "kept" {
		t.Errorf("player mark after dragging: got %v, want it untouched", got)
	}

	// The list on screen now has one track more than the server's.
	must(t, servertest.Playlists(db).RemoveTrack(ctx, userID, playlist, 2))
	drag(2, 0)
	wantTitles("rejected move reloads", "a", "b")
}

func TestAddToPlaylistFromPopup(t *testing.T) {
	ctx := context.Background()
	db, page, userID, playlist := signedIn(t)
	_, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: "a", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	must(t, err)
	must(t, goTo(page, "/"))
	popup := page.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Playlists para a"})
	if visible, err := popup.IsVisible(); err != nil || visible {
		t.Fatalf("popup before the click: visible %v, err %v", visible, err)
	}

	must(t, page.Locator(`button[aria-label="Adicionar a à playlist"]`).Click())
	must(t, popup.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "rock"}).Click())
	must(t, popup.GetByText("Adicionada a rock").WaitFor())
	// The message stays long enough to be read, then the popup goes by itself.
	if err := popup.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateHidden}); err != nil {
		t.Fatalf("popup never closed after adding: %v", err)
	}
	must(t, page.Locator(`button[aria-label="Adicionar a à playlist"]`).Click())
	if text, err := popup.Locator("output").TextContent(); err != nil || text != "" {
		t.Errorf("message on reopening: %q, err %v; want none", text, err)
	}

	songs, _, err := servertest.Playlists(db).Page(ctx, userID, playlist, -1, 10)
	must(t, err)
	if len(songs) != 1 || songs[0].Title != "a" {
		t.Errorf("stored songs: got %+v, want the one added", songs)
	}
}

func TestNewPlaylistOpensInAModal(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/playlists"))
	dialog := page.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Nova playlist"})
	name := dialog.GetByLabel("Nome")
	if visible, err := dialog.IsVisible(); err != nil || visible {
		t.Fatalf("dialog on arrival: visible %v, err %v", visible, err)
	}

	openNewPlaylist(t, page)
	// Spaces pass the browser's "required", so it is the server that refuses them.
	must(t, name.Fill("   "))
	must(t, name.Press("Enter"))
	if err := dialog.GetByRole("alert").WaitFor(); err != nil {
		t.Fatalf("blank name: the error never showed in the dialog: %v", err)
	}
	if modal, err := dialog.Evaluate(`dialog => dialog.matches(":modal")`, nil); err != nil || modal != true {
		t.Fatalf("blank name: dialog modal: %v, err %v", modal, err)
	}

	must(t, name.Fill("samba"))
	must(t, name.Press("Enter"))
	must(t, page.Locator(`.playlists a:text-is("samba")`).WaitFor())
	must(t, dialog.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateHidden}))
}

func openNewPlaylist(t *testing.T, page playwright.Page) {
	t.Helper()
	must(t, page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Nova playlist"}).Click())
}

// The play button takes the number's place, which must not push anything around.
func TestHoverDoesNotShiftTheTracks(t *testing.T) {
	ctx := context.Background()
	db, page, userID, playlist := signedIn(t)
	song, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: "a", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	must(t, err)
	must(t, servertest.Playlists(db).AddSong(ctx, userID, playlist, song))

	for _, path := range []string{"/", fmt.Sprintf("/playlists/%d", playlist)} {
		must(t, goTo(page, path))
		row := page.Locator("tbody tr").First()
		layout := func() string {
			t.Helper()
			title, err := row.Locator(".track-title").BoundingBox()
			must(t, err)
			box, err := row.BoundingBox()
			must(t, err)
			return fmt.Sprintf("title at (%v, %v), row height %v", title.X, title.Y, box.Height)
		}
		must(t, page.Mouse().Move(0, 0))
		before := layout()
		must(t, row.Hover())
		if after := layout(); after != before {
			t.Errorf("GET %s: hovering moved the track from %s to %s", path, before, after)
		}
	}
}

func TestDeletePlaylist(t *testing.T) {
	db, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	_, err := page.Evaluate(`document.querySelector("#player").dataset.mark = "kept"`)
	must(t, err)

	button := page.Locator(".delete-playlist")
	confirm := page.GetByRole("dialog")
	answer := func(name string) {
		t.Helper()
		must(t, button.Click())
		must(t, confirm.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: name}).Click())
	}

	answer("Cancelar")
	if _, err := servertest.Playlists(db).Get(ctx, userID, playlist); err != nil {
		t.Fatalf("playlist after dismissing the confirmation: %v", err)
	}

	answer("Apagar playlist")
	must(t, page.WaitForURL("**/playlists"))
	must(t, page.Locator(`h1:text-is("Playlists")`).WaitFor())
	if _, err := servertest.Playlists(db).Get(ctx, userID, playlist); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("playlist after confirming: got err %v, want ErrNotFound", err)
	}
	mark, err := page.Evaluate(`document.querySelector("#player").dataset.mark`)
	must(t, err)
	if mark != "kept" {
		t.Errorf("player mark after deleting: got %v, want it untouched", mark)
	}
}

// signedIn serves a fresh site, registers a user through the page and gives that
// user an empty playlist.
func signedIn(t *testing.T) (db *database.DB, page playwright.Page, userID, playlist int64) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { db.Close() })
	// The page's behaviour is under test, not the transport: HTTP/3 has its own tests.
	srv := httptest.NewTLSServer(server.New(db))
	t.Cleanup(srv.Close)

	page = newPage(t, srv.URL)
	must(t, goTo(page, "/login"))
	form := page.Locator(`form[action="/register"]`)
	must(t, form.Locator(`[name=username]`).Fill("ana"))
	must(t, form.Locator(`[name=password]`).Fill("correct horse battery"))
	must(t, form.Locator("button").Click())
	must(t, page.WaitForURL(srv.URL+"/"))

	userID, _, err = servertest.Accounts(db).PasswordHash(ctx, "ana")
	must(t, err)
	playlist, err = servertest.Playlists(db).Create(ctx, userID, "rock")
	must(t, err)
	return db, page, userID, playlist
}

func TestRenamePlaylist(t *testing.T) {
	db, page, userID, playlist := signedIn(t)
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))
	title := page.Locator("h1 input")

	// The server's answer swaps in a title whose default is the stored name.
	settled := func(step, want string) {
		t.Helper()
		_, err := page.WaitForFunction(`want => {
			const title = document.querySelector("h1 input");
			return !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				title.defaultValue === want && title.value === want;
		}`, want)
		if err != nil {
			t.Fatalf("%s: title never became %q: %v", step, want, err)
		}
		got, err := servertest.Playlists(db).Get(context.Background(), userID, playlist)
		must(t, err)
		if got.Name != want {
			t.Fatalf("%s: stored %q, want %q", step, got.Name, want)
		}
	}

	must(t, title.Fill("metal"))
	must(t, title.Press("Enter"))
	settled("enter", "metal")

	must(t, title.Fill("samba"))
	must(t, title.Blur())
	settled("leaving the field", "samba")

	must(t, title.Fill("discarded"))
	must(t, title.Press("Escape"))
	settled("escape", "samba")

	must(t, title.Fill("   "))
	must(t, title.Press("Enter"))
	// htmx drops error responses unless told otherwise.
	if err := page.Locator(`[role=alert]:text-is("Dê um nome à playlist.")`).WaitFor(); err != nil {
		t.Fatalf("blank name: error never showed: %v", err)
	}
	settled("blank name", "samba")
}

func TestAdminEditsCatalog(t *testing.T) {
	db, page, _, _ := signedIn(t)
	ctx := context.Background()
	must(t, servertest.Accounts(db).SetAdmin(ctx, "ana", true))
	id, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: "faixa01", Artist: "desconhecido", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	must(t, err)
	must(t, goTo(page, "/"))
	title := page.Locator(`.tracks [name=title]`)
	artist := page.Locator(`.tracks [name=artist]`)

	// save runs act, which must send a PATCH, and waits for the answer.
	save := func(act func() error) {
		t.Helper()
		_, err := page.ExpectResponse("**/admin/songs/*", act)
		must(t, err)
	}
	wantSong := func(step, wantTitle, wantArtist string) {
		t.Helper()
		// The fields settle just after the response.
		_, err := page.WaitForFunction(`want => ["title", "artist"].every((name, i) => {
			const field = document.querySelector(".tracks [name=" + name + "]");
			return field.value === want[i] && field.defaultValue === want[i];
		})`, []any{wantTitle, wantArtist})
		if err != nil {
			t.Fatalf("%s: fields never showed %q by %q: %v", step, wantTitle, wantArtist, err)
		}
		song, err := servertest.Songs(db).Get(ctx, id)
		must(t, err)
		if song.Title != wantTitle || song.Artist != wantArtist {
			t.Fatalf("%s: stored %q by %q, want %q by %q", step, song.Title, song.Artist, wantTitle, wantArtist)
		}
	}

	must(t, title.Fill(" Aquarela "))
	save(func() error { return title.Press("Enter") })
	wantSong("enter", "Aquarela", "desconhecido")

	must(t, artist.Fill("Toquinho"))
	save(func() error { return artist.Blur() })
	wantSong("leaving the field", "Aquarela", "Toquinho")

	must(t, artist.Fill("discarded"))
	must(t, artist.Press("Escape"))
	wantSong("escape", "Aquarela", "Toquinho")

	must(t, title.Fill("   "))
	save(func() error { return title.Press("Enter") })
	wantSong("blank title is refused", "Aquarela", "Toquinho")
}

func TestPlaylistPlaysInSequence(t *testing.T) {
	db, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	var ids []int64
	for _, title := range []string{"a", "b", "c"} {
		id, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		must(t, err)
		must(t, servertest.Playlists(db).AddSong(ctx, userID, playlist, id))
		ids = append(ids, id)
	}
	must(t, goTo(page, fmt.Sprintf("/playlists/%d", playlist)))

	playing := func(step string, id int64, title string) {
		t.Helper()
		src := fmt.Sprintf("/songs/%d/audio", id)
		selector := fmt.Sprintf(`#player[src="%s"]:not(.htmx-settling):not(.htmx-added)`, src)
		// Without native controls the <audio> takes no space on screen.
		attached := playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateAttached}
		if err := page.Locator(selector).WaitFor(attached); err != nil {
			t.Fatalf("%s: player never got %s: %v", step, src, err)
		}
		if err := page.Locator(fmt.Sprintf(`#now-playing .now-title:text-is("%s")`, title)).WaitFor(); err != nil {
			t.Fatalf("%s: now playing never showed %q: %v", step, title, err)
		}
	}
	// The files are not real audio, so the end of a track is simulated.
	end := func() {
		t.Helper()
		// htmx wires the new player up just after swapping it in.
		page.WaitForTimeout(100)
		must(t, page.Locator("#player").DispatchEvent("ended", nil))
	}

	row := page.Locator("tbody tr").Nth(1)
	must(t, row.Hover())
	must(t, row.Locator(".play").Click())
	playing("play the second track", ids[1], "b")
	end()
	playing("after it ends", ids[2], "c")
	// No loop back to the first one.
	if off, err := page.Locator(`.transport button[aria-label="Próxima"]`).IsDisabled(); err != nil || !off {
		t.Errorf("next button on the last track: disabled %v, err %v; want true", off, err)
	}
	table := page.GetByRole("table", playwright.PageGetByRoleOptions{Name: "Faixas"})
	must(t, table.GetByRole("columnheader", playwright.LocatorGetByRoleOptions{Name: "Ações"}).WaitFor())
}

func TestNavigationKeepsThePlayer(t *testing.T) {
	db, page, userID, playlist := signedIn(t)
	ctx := context.Background()
	for _, title := range []string{"a", "b"} {
		id, _, err := servertest.Songs(db).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		must(t, err)
		must(t, servertest.Playlists(db).AddSong(ctx, userID, playlist, id))
	}
	must(t, goTo(page, "/"))
	// Lost if the page reloads or the player is replaced.
	_, err := page.Evaluate(`document.querySelector("#player").dataset.mark = "kept"`)
	must(t, err)

	// at waits for the page at path to be on screen, with the same player.
	at := func(step, path, heading, current string) {
		t.Helper()
		_, err := page.WaitForFunction(`([path, heading, current]) => {
			const title = document.querySelector("#content h1 input")?.value ??
				document.querySelector("#content h1")?.textContent;
			return !document.querySelector(".htmx-request, .htmx-swapping, .htmx-settling") &&
				location.pathname === path && title === heading &&
				document.querySelector(".nav [aria-current=page]")?.textContent === current &&
				document.querySelectorAll("#content").length === 1;
		}`, []any{path, heading, current})
		if err != nil {
			t.Fatalf("%s: never showed %s titled %q under %q: %v", step, path, heading, current, err)
		}
		mark, err := page.Evaluate(`document.querySelector("#player").dataset.mark ?? "gone"`)
		must(t, err)
		if mark != "kept" {
			t.Fatalf("%s: the player was replaced", step)
		}
	}
	click := func(selector string) {
		t.Helper()
		must(t, page.Locator(selector).Click())
	}
	detail := fmt.Sprintf("/playlists/%d", playlist)
	// drag moves the first track down and waits for the server to take it.
	drag := func(step string) {
		t.Helper()
		_, err := page.ExpectResponse("**/move", func() error {
			return page.Locator(".drag-handle").First().DragTo(page.Locator("tbody tr").Nth(1))
		})
		if err != nil {
			t.Fatalf("%s: dragging moved nothing: %v", step, err)
		}
	}

	click(`.nav a:text-is("Playlists")`)
	at("menu to playlists", "/playlists", "Playlists", "Playlists")

	openNewPlaylist(t, page)
	must(t, page.Locator(".new-playlist [name=name]").Fill("samba"))
	click(".new-playlist button")
	must(t, page.Locator(`.playlists a:text-is("samba")`).WaitFor())
	at("create a playlist", "/playlists", "Playlists", "Playlists")

	click(`.playlists a:text-is("rock")`)
	at("open a playlist", detail, "rock", "Playlists")
	drag("arriving by link")
	at("after dragging", detail, "rock", "Playlists")

	click(`.nav a:text-is("Catálogo")`)
	at("menu to catalog", "/", "Catálogo", "Catálogo")
	// The catalog's own htmx attributes must survive arriving this way.
	click(".add-button >> nth=0")
	click(".add-to >> nth=0 >> button >> nth=0")
	must(t, page.Locator(`.add-to output:has-text("Adicionada a")`).First().WaitFor())

	_, err = page.GoBack()
	must(t, err)
	at("back", detail, "rock", "Playlists")
	drag("arriving by the back button")
	at("after dragging again", detail, "rock", "Playlists")

	click(".wordmark")
	at("wordmark", "/", "Catálogo", "Catálogo")

	// Back must show what is stored now, not a copy kept from the last visit:
	// tracks are addressed by position.
	must(t, servertest.Playlists(db).RemoveTrack(ctx, userID, playlist, 0))
	_, err = page.GoBack()
	must(t, err)
	at("back after a change", detail, "rock", "Playlists")
	if n, err := page.Locator(".drag-handle").Count(); err != nil || n != 2 {
		t.Errorf("back after a change: got %d tracks, err %v; want 2", n, err)
	}
}

func TestExpiredSessionLeadsToLogin(t *testing.T) {
	for name, leave := range map[string]func(playwright.Page) error{
		"a link": func(page playwright.Page) error {
			return page.Locator(`.nav a:text-is("Catálogo")`).Click()
		},
		"the back button": func(page playwright.Page) error {
			_, err := page.GoBack()
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, page, _, _ := signedIn(t)
			must(t, goTo(page, "/"))
			must(t, page.Locator(`.nav a:text-is("Playlists")`).Click())
			must(t, page.Locator(`h1:text-is("Playlists")`).WaitFor())

			must(t, page.Context().ClearCookies())
			must(t, leave(page))

			// The whole window, not the login page inside the old one.
			err := page.Locator("body.gate").WaitFor()
			if n, _ := page.Locator(".sidebar").Count(); err != nil || n != 0 || !strings.HasSuffix(page.URL(), "/login") {
				t.Fatalf("got %s with %d sidebars, err %v; want the login page alone", page.URL(), n, err)
			}
		})
	}
}

func newPage(t *testing.T, baseURL string) playwright.Page {
	t.Helper()
	pw, err := playwright.Run()
	must(t, err)
	t.Cleanup(func() { pw.Stop() })
	browser, err := pw.Chromium.Launch()
	must(t, err)
	t.Cleanup(func() { browser.Close() })
	page, err := browser.NewPage(playwright.BrowserNewPageOptions{
		BaseURL:           playwright.String(baseURL),
		IgnoreHttpsErrors: playwright.Bool(true),
	})
	must(t, err)
	page.SetDefaultTimeout(5000)
	return page
}

func goTo(page playwright.Page, path string) error {
	_, err := page.Goto(path)
	return err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
