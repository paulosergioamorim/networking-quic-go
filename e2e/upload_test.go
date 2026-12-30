//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestUploadKeepsThePlayerPlaying(t *testing.T) {
	db, page, _, _ := signedIn(t)
	audio := silentWAV(30)
	_, _, err := servertest.Songs(db).Add(context.Background(), songs.Song{Title: "first", Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
	must(t, err)
	must(t, goTo(page, "/"))

	until := func(step, js string) {
		t.Helper()
		if _, err := page.WaitForFunction(js, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(5000)}); err != nil {
			t.Fatalf("%s: never true: %s: %v", step, js, err)
		}
	}
	row := page.Locator("tbody tr").First()
	must(t, row.Hover())
	must(t, row.Locator(".play").Click())
	until("play", `() => !document.querySelector("#player").paused`)
	// Marks this <audio>, to tell it from a replacement.
	_, err = page.Evaluate(`() => { document.querySelector("#player").marked = true }`)
	must(t, err)

	frame := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)
	openUpload(t, page)
	form := page.Locator("form.upload")
	must(t, form.Locator(`[name=title]`).Fill("Night Drive"))
	must(t, form.Locator(`[name=files]`).SetInputFiles([]playwright.InputFile{
		{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: bytes.Repeat(frame, 40)},
	}))
	must(t, form.Locator("button").Click())

	until("new row", `() => document.querySelectorAll("#songs tr").length === 2`)
	// A status region, so that a screen reader announces it.
	must(t, page.GetByRole("status").GetByText("1 arquivo na fila").WaitFor())
	until("count", `() => document.querySelector("#song-count").textContent.trim() === "2 músicas"`)
	until("form cleared", `() => document.querySelector("form.upload [name=title]").value === ""`)
	until("still playing", `() => { const a = document.querySelector("#player"); return a.marked && !a.paused }`)

	// The rest of the page is inert while the modal is open.
	must(t, page.Keyboard().Press("Escape"))
	added := page.Locator("#songs tr").Nth(1)
	must(t, added.Hover())
	must(t, added.Locator(".play").Click())
	until("play the new song", `() => document.querySelector(".now-title")?.textContent === "Night Drive"`)
}

func TestUploadOpensInAModal(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	dialog := page.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Enviar música"})
	shown := func(step string, want bool) {
		t.Helper()
		state := playwright.WaitForSelectorStateHidden
		if want {
			state = playwright.WaitForSelectorStateVisible
		}
		if err := dialog.WaitFor(playwright.LocatorWaitForOptions{State: state}); err != nil {
			t.Fatalf("%s: dialog never became %s: %v", step, *state, err)
		}
	}

	shown("on arrival", false)
	openUpload(t, page)
	shown("after the button", true)
	// Only a modal dialog makes the rest of the page inert.
	if modal, err := dialog.Evaluate(`dialog => dialog.matches(":modal")`, nil); err != nil || modal != true {
		t.Fatalf("dialog modal: %v, err %v", modal, err)
	}
	must(t, page.Keyboard().Press("Escape"))
	shown("after Escape", false)
	openUpload(t, page)
	must(t, dialog.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Fechar"}).Click())
	shown("after the close button", false)
}

func openUpload(t *testing.T, page playwright.Page) {
	t.Helper()
	must(t, page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Enviar música"}).Click())
}

func TestClosingTheUploadModalClearsItsMessage(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	openUpload(t, page)
	form := page.Locator("form.upload")
	must(t, form.Locator(`[name=files]`).SetInputFiles([]playwright.InputFile{
		{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: []byte("just some text")},
	}))
	must(t, form.Locator("button").Click())
	must(t, page.Locator("#upload-result p").WaitFor())

	must(t, page.Keyboard().Press("Escape"))
	openUpload(t, page)
	if text, err := page.Locator("#upload-result").TextContent(); err != nil || text != "" {
		t.Errorf("message on reopening: %q, err %v; want none", text, err)
	}
}

// htmx leaves 4xx responses out of the page unless told otherwise.
func TestUploadErrorsAreShown(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	openUpload(t, page)
	form := page.Locator("form.upload")

	tests := []struct {
		name    string
		content []byte
		message string
	}{
		{"not-an-mp3.mp3", []byte("just some text"), "O arquivo não é um MP3."},
		{"too-big.mp3", make([]byte, 21<<20), "Arquivo grande demais."},
	}
	for _, tt := range tests {
		must(t, form.Locator(`[name=files]`).SetInputFiles([]playwright.InputFile{
			{Name: tt.name, MimeType: "audio/mpeg", Buffer: tt.content},
		}))
		must(t, form.Locator("button").Click())
	}

	must(t, page.Keyboard().Press("Escape"))
	must(t, page.Locator(`.nav a[href="/uploads"]`).Click())
	for _, tt := range tests {
		row := page.Locator("#upload-queue li", playwright.PageLocatorOptions{HasText: tt.name})
		if err := row.GetByText(tt.message).WaitFor(playwright.LocatorWaitForOptions{Timeout: playwright.Float(10000)}); err != nil {
			shown, _ := row.TextContent()
			t.Fatalf("%s: row shows %q, want %q: %v", tt.name, shown, tt.message, err)
		}
	}
}

// The form is cleared on sending, so what made the server refuse a file has to be
// correctable where the refusal shows.
func TestFailedUploadCanBeCorrected(t *testing.T) {
	db, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	openUpload(t, page)
	form := page.Locator("form.upload")
	frame := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)
	long := strings.Repeat("a", 201)
	must(t, form.Locator(`[name=title]`).Fill(long))
	must(t, form.Locator(`[name=files]`).SetInputFiles([]playwright.InputFile{
		{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: bytes.Repeat(frame, 40)},
	}))
	must(t, form.Locator("button").Click())
	must(t, page.Keyboard().Press("Escape"))
	must(t, page.Locator(`.nav a[href="/uploads"]`).Click())

	row := page.Locator("#upload-queue li")
	must(t, row.GetByText("Título grande demais.").WaitFor())
	title := row.GetByLabel("Título")
	if sent, err := title.InputValue(); err != nil || sent != long {
		t.Fatalf("title to correct: %q, err %v; want the one sent", sent, err)
	}
	must(t, title.Fill("Night Drive"))
	must(t, row.GetByLabel("Artista").Fill("Kavinsky"))
	must(t, title.Press("Enter"))
	must(t, row.GetByText("Adicionada: Night Drive — Kavinsky").WaitFor())

	songs, err := servertest.Songs(db).Page(context.Background(), songs.ByTitle, nil, 10)
	must(t, err)
	if len(songs) != 1 || songs[0].Title != "Night Drive" || songs[0].Artist != "Kavinsky" {
		t.Errorf("stored songs: got %+v, want the corrected one", songs)
	}
	// Nothing is left to correct.
	if visible, err := title.IsVisible(); err != nil || visible {
		t.Errorf("title field after the upload: visible %v, err %v", visible, err)
	}
}

// The empty catalog needs its table already, for the first song to go into.
func TestFirstUploadShowsInTheCatalog(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	openUpload(t, page)
	form := page.Locator("form.upload")
	frame := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)
	must(t, form.Locator(`[name=title]`).Fill("Night Drive"))
	must(t, form.Locator(`[name=files]`).SetInputFiles([]playwright.InputFile{
		{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: bytes.Repeat(frame, 40)},
	}))
	must(t, form.Locator("button").Click())
	must(t, page.GetByRole("status").GetByText("1 arquivo na fila").WaitFor())
	must(t, page.Keyboard().Press("Escape"))
	must(t, page.GetByRole("table", playwright.PageGetByRoleOptions{Name: "Músicas"}).GetByText("Night Drive").WaitFor())
}
