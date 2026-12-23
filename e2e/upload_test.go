//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestUploadKeepsThePlayerPlaying(t *testing.T) {
	st, page, _, _ := signedIn(t)
	audio := silentWAV(30)
	_, _, err := st.AddSong(context.Background(), store.Song{Title: "first", Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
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
	form := page.Locator("form.upload")
	must(t, form.Locator(`[name=title]`).Fill("Night Drive"))
	must(t, form.Locator(`[name=file]`).SetInputFiles([]playwright.InputFile{
		{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: bytes.Repeat(frame, 40)},
	}))
	must(t, form.Locator("button").Click())

	until("new row", `() => document.querySelectorAll("#songs tr").length === 2`)
	until("result", `() => document.querySelector("#upload-result").textContent.includes("Adicionada: Night Drive")`)
	until("count", `() => document.querySelector("#song-count").textContent.trim() === "2 músicas"`)
	until("form cleared", `() => document.querySelector("form.upload [name=title]").value === ""`)
	until("still playing", `() => { const a = document.querySelector("#player"); return a.marked && !a.paused }`)

	added := page.Locator("#songs tr").Nth(1)
	must(t, added.Hover())
	must(t, added.Locator(".play").Click())
	until("play the new song", `() => document.querySelector(".now-title")?.textContent === "Night Drive"`)
}

// htmx leaves 4xx responses out of the page unless told otherwise.
func TestUploadErrorsAreShown(t *testing.T) {
	_, page, _, _ := signedIn(t)
	must(t, goTo(page, "/"))
	form := page.Locator("form.upload")

	tests := []struct {
		name    string
		content []byte
		message string
	}{
		{"not an MP3", []byte("just some text"), "O arquivo não é um MP3."},
		{"over the size limit", make([]byte, 21<<20), "Arquivo grande demais."},
	}
	for _, tt := range tests {
		must(t, form.Locator(`[name=title]`).Fill("Night Drive"))
		must(t, form.Locator(`[name=file]`).SetInputFiles([]playwright.InputFile{
			{Name: "a.mp3", MimeType: "audio/mpeg", Buffer: tt.content},
		}))
		must(t, form.Locator("button").Click())

		_, err := page.WaitForFunction(
			`message => document.querySelector("#upload-result [role=alert]")?.textContent === message`,
			tt.message, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(10000)})
		if err != nil {
			shown, _ := page.Locator("#upload-result").TextContent()
			t.Fatalf("%s: #upload-result shows %q, want %q: %v", tt.name, shown, tt.message, err)
		}
		// What was typed stays, to correct and send again.
		if title, err := form.Locator(`[name=title]`).InputValue(); err != nil || title != "Night Drive" {
			t.Fatalf("%s: title field holds %q, err %v; want Night Drive", tt.name, title, err)
		}
	}
}
