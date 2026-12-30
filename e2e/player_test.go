//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// silentWAV is real audio the browser can play and seek: 8-bit mono at 8 kHz.
func silentWAV(seconds int) []byte {
	const rate = 8000
	data := bytes.Repeat([]byte{128}, rate*seconds)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	// fmt chunk: its size, PCM, mono, sample rate, byte rate, block size, bits.
	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate), uint16(1), uint16(8)} {
		binary.Write(&b, binary.LittleEndian, field)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func TestPlayerControls(t *testing.T) {
	st, page, _, _ := signedIn(t)
	ctx := context.Background()
	// Different content, so the second song is not taken for a copy of the first.
	for i, title := range []string{"first", "second"} {
		audio := silentWAV(30 + i)
		_, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
		must(t, err)
	}
	must(t, goTo(page, "/"))

	until := func(step, condition string) {
		t.Helper()
		js := fmt.Sprintf(`() => { const audio = document.querySelector("#player"); return %s; }`, condition)
		if _, err := page.WaitForFunction(js, nil); err != nil {
			t.Fatalf("%s: never true: %s: %v", step, condition, err)
		}
	}
	play := func(n int) {
		t.Helper()
		row := page.Locator("tbody tr").Nth(n)
		must(t, row.Hover())
		must(t, row.Locator(".play").Click())
	}
	toggle := page.Locator(".toggle")

	if disabled, err := toggle.IsDisabled(); err != nil || !disabled {
		t.Fatalf("toggle with nothing to play: disabled %v, err %v; want true", disabled, err)
	}
	play(0)
	until("play a song", `!audio.paused && !audio.controls`)
	until("shows length", `document.querySelector(".time.total").textContent === "0:30"`)

	must(t, page.Locator(`.toggle[aria-label="Pausar"]`).Click())
	until("pause", `audio.paused`)
	must(t, page.Locator(`.toggle[aria-label="Tocar"]`).Click())
	until("resume", `!audio.paused`)

	must(t, toggle.Click())
	must(t, page.Locator(".seek").Fill("20"))
	until("seek", `Math.abs(audio.currentTime - 20) < 0.5`)
	until("shows position", `document.querySelector(".time.elapsed").textContent === "0:20"`)

	must(t, page.Locator(".volume-level").Fill("0.25"))
	until("volume", `audio.volume === 0.25`)
	must(t, page.Locator(".mute").Click())
	until("mute", `audio.muted`)

	// Each song arrives in a new <audio>, which must inherit these.
	play(1)
	until("next song", `audio.duration === 31 && audio.volume === 0.25 && audio.muted`)
	until("next song's length", `document.querySelector(".time.total").textContent === "0:31"`)
}

func TestNextButton(t *testing.T) {
	st, page, _, _ := signedIn(t)
	for i, title := range []string{"first", "second"} {
		audio := silentWAV(30 + i)
		_, _, err := servertest.Songs(st).Add(context.Background(), songs.Song{Title: title, Mime: "audio/wav"}, bytes.NewReader(audio), int64(len(audio)))
		must(t, err)
	}
	must(t, goTo(page, "/"))
	next := page.Locator(`.transport button[aria-label="Próxima"]`)
	wantDisabled := func(step string, want bool) {
		t.Helper()
		if disabled, err := next.IsDisabled(); err != nil || disabled != want {
			t.Fatalf("%s: next button disabled %v, err %v; want %v", step, disabled, err, want)
		}
	}
	playing := func(title string) {
		t.Helper()
		_, err := page.WaitForFunction(
			`title => document.querySelector(".now-title")?.textContent === title && !document.querySelector("#player").paused`,
			title)
		must(t, err)
	}

	must(t, next.WaitFor())
	wantDisabled("nothing to play", true)

	row := page.Locator("tbody tr").First()
	must(t, row.Hover())
	must(t, row.Locator(".play").Click())
	playing("first")
	wantDisabled("first song", false)

	must(t, next.Click())
	playing("second")
	wantDisabled("last song", false)
	must(t, next.Click())
	playing("first")
}
