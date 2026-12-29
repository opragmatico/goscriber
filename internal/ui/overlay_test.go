package ui

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/opragmatico/goscriber/internal/audio"
	"github.com/opragmatico/goscriber/internal/config"
)

func newTestOverlay(t *testing.T, style config.OverlayStyle) (*Overlay, *int) {
	t.Helper()
	cancels := 0
	o := NewOverlay(test.NewTempApp(t), OverlayOptions{
		Style:    style,
		Position: config.OverlayBottom,
		OnCancel: func() { cancels++ },
	})
	return o, &cancels
}

func TestOverlayRecordingThenTranscribing(t *testing.T) {
	o, cancels := newTestOverlay(t, config.OverlayMinimal)
	if o.Window() != nil || o.Visible() {
		t.Fatal("nothing should be on screen before a recording")
	}
	t0 := time.Unix(1000, 0)
	o.SetState(OverlayRecording, t0)
	if !o.Visible() || o.Window() == nil {
		t.Fatal("recording should show the overlay")
	}
	if !o.meter.Visible() || !o.clock.Visible() || o.status.Visible() || o.dot.FillColor != overlayRed {
		t.Error("recording shows the red dot, the meter and the clock")
	}
	if o.Elapsed() != "0:00" {
		t.Errorf("clock %q", o.Elapsed())
	}
	o.Tick(t0.Add(65*time.Second + 300*time.Millisecond))
	if o.Elapsed() != "1:05" {
		t.Errorf("clock %q after 65 s", o.Elapsed())
	}
	if s := o.Window().Canvas().Size(); s.Width != overlayWidth || s.Height != overlayHeight {
		t.Errorf("window %v, want the minimal pill", s)
	}

	o.SetLevel(audio.Level{RMS: 1})
	o.SetLevel(audio.Level{RMS: 0.0005})
	lv := o.Levels()
	if lv[len(lv)-2] != 1 || lv[len(lv)-1] != 0 || lv[0] != 0 {
		t.Errorf("meter %v, want full scale then silence at the right", lv)
	}

	o.SetState(OverlayTranscribing, t0.Add(70*time.Second))
	if !o.Visible() || o.meter.Visible() || o.clock.Visible() || !o.status.Visible() || o.status.Text != LabelTranscribingOverlay {
		t.Error("transcribing replaces the meter and clock with the label")
	}
	if o.dot.FillColor == overlayRed {
		t.Error("the dot should not stay red while transcribing")
	}

	test.Tap(o.cancel)
	if *cancels != 1 {
		t.Errorf("cancel ran %d times", *cancels)
	}

	o.SetState(OverlayHidden, t0)
	if o.Visible() {
		t.Error("idle hides the overlay")
	}

	// The next recording starts from zero.
	o.SetState(OverlayRecording, t0.Add(time.Hour))
	if o.Elapsed() != "0:00" || o.Levels()[meterBars-2] != 0 {
		t.Errorf("clock %q, meter %v: a new recording starts afresh", o.Elapsed(), o.Levels())
	}
}

func TestOverlayNoneShowsNothing(t *testing.T) {
	o, _ := newTestOverlay(t, config.OverlayNone)
	o.SetState(OverlayRecording, time.Now())
	if o.Visible() || o.Window() != nil {
		t.Error("the none style never shows the overlay")
	}

	// Switching to none while shown hides it; switching back shows it.
	o, _ = newTestOverlay(t, config.OverlayMinimal)
	o.SetState(OverlayRecording, time.Now())
	o.SetStyle(config.OverlayNone, config.OverlayTop)
	if o.Visible() {
		t.Error("the none style should hide the overlay at once")
	}
	o.SetStyle(config.OverlayMinimal, config.OverlayTop)
	if !o.Visible() {
		t.Error("leaving the none style mid-recording shows the overlay again")
	}
}

func TestOverlayLiveGrowsForInterimText(t *testing.T) {
	o, _ := newTestOverlay(t, config.OverlayLive)
	o.SetState(OverlayRecording, time.Now())
	if s := o.Window().Canvas().Size(); s.Width != overlayWidth {
		t.Errorf("window %v before any text", s)
	}
	o.SetInterim("hello ", "there")
	if stable, tail := o.InterimParts(); o.Interim() != "hello there" || stable != "hello " || tail != "there" {
		t.Errorf("interim %q: %q + %q", o.Interim(), stable, tail)
	}
	if o.textStable.Style.ColorName == o.textTail.Style.ColorName {
		t.Error("the changing end should look different from the settled start")
	}
	s := o.Window().Canvas().Size()
	if s.Width != overlayLiveWidth || s.Height <= overlayHeight {
		t.Errorf("window %v, want the live pill grown for the text", s)
	}

	// The minimal style never shows text.
	o.SetStyle(config.OverlayMinimal, config.OverlayBottom)
	if o.Interim() != "" || o.Window().Canvas().Size().Width != overlayWidth {
		t.Error("the minimal style shows no text")
	}
}

func TestOverlayHelpers(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0:00", 999 * time.Millisecond: "0:00", 59 * time.Second: "0:59",
		61 * time.Second: "1:01", 10*time.Minute + 5*time.Second: "10:05", -time.Second: "0:00",
	} {
		if got := formatElapsed(d); got != want {
			t.Errorf("formatElapsed(%v) = %q, want %q", d, got, want)
		}
	}
	if got := meterLevel(audio.Level{RMS: 0.0316}); got < 0.49 || got > 0.51 {
		t.Errorf("-30 dBFS fills %v of the meter, want half", got)
	}
}

// speak feeds the overlay a transcript a word at a time, the last two words
// still changing, and calls check with what it shows after each.
func speak(o *Overlay, words []string, check func(said int, lines []string)) {
	for i := 1; i <= len(words); i++ {
		settled, text := strings.Join(words[:max(i-2, 0)], " "), strings.Join(words[:i], " ")
		o.SetInterim(text[:len(settled)], text[len(settled):])
		check(i, strings.Split(o.Interim(), "\n"))
	}
}

const longDictation = "So the first thing I want to talk about today is how the overlay shows the words while I am " +
	"still speaking because the whole paragraph kept jumping around every time a new word arrived and that made " +
	"it really hard to read what I had just said"

func TestOverlayLiveTextFitsAndKeepsTheNewestWords(t *testing.T) {
	o, _ := newTestOverlay(t, config.OverlayLive)
	o.SetState(OverlayRecording, time.Now())
	words := strings.Fields(longDictation)
	speak(o, words, func(said int, lines []string) {
		if len(lines) > overlayTextLines {
			t.Fatalf("%d lines after %d words, want at most %d: %q", len(lines), said, overlayTextLines, lines)
		}
		if need, size := o.text.MinSize(), o.text.Size(); need.Height > size.Height || need.Width > size.Width {
			t.Fatalf("the text needs %v but has %v: %q", need, size, lines)
		}
		// Whole words, up to the newest.
		shown := strings.Fields(strings.Join(lines, " "))
		if want := words[said-len(shown) : said]; !slices.Equal(shown, want) {
			t.Fatalf("shows %q, want %q", shown, want)
		}
		if _, tail := o.InterimParts(); !slices.Equal(strings.Fields(tail), words[max(said-2, 0):said]) {
			t.Fatalf("changing end %q after %q", tail, words[:said])
		}
	})
}

func TestOverlayLiveTextScrollsByWholeLines(t *testing.T) {
	o, _ := newTestOverlay(t, config.OverlayLive)
	o.SetState(OverlayRecording, time.Now())
	var prev []string
	scrolls := 0
	speak(o, strings.Fields(longDictation), func(_ int, lines []string) {
		if len(prev) == overlayTextLines && lines[0] != prev[0] {
			if lines[0] != prev[1] {
				t.Fatalf("%q became %q: a line should only move up whole", prev, lines)
			}
			scrolls++
		}
		prev = lines
	})
	if scrolls == 0 {
		t.Fatal("the text never scrolled")
	}

	// A word that is taken back does not scroll the text down again.
	first := prev[0]
	o.SetInterim(strings.TrimSuffix(longDictation, " said"), "")
	if got := strings.Split(o.Interim(), "\n"); got[0] != first {
		t.Errorf("shows %q after a word was taken back, want %q to stay", got, first)
	}

	// When the text that scrolled off changes, what is shown follows it.
	o.SetInterim("Something else", " entirely")
	if o.Interim() != "Something else entirely" {
		t.Errorf("shows %q after the whole text changed", o.Interim())
	}

	// The next recording starts from its own first line, even when it says
	// the same.
	o.SetInterim(longDictation, "")
	o.SetState(OverlayHidden, time.Now())
	o.SetState(OverlayRecording, time.Now())
	o.SetInterim("So the first", " thing")
	if o.Interim() != "So the first thing" {
		t.Errorf("shows %q in a new recording", o.Interim())
	}
}

func TestWrapLines(t *testing.T) {
	fits := func(s string) bool { return utf8.RuneCountInString(s) <= 10 }
	for _, tc := range []struct {
		name, text string
		from       int
		want       []string
	}{
		{"empty", "", 0, nil},
		{"only spaces", "  ", 0, nil},
		{"one line", "one two", 0, []string{"one two"}},
		{"exactly full", "one two 10 more", 0, []string{"one two 10", "more"}},
		{"spaces around", " one  two ", 0, []string{"one  two"}},
		{"from the second line", "one two 10 more", 11, []string{"more"}},
		{"too long a word", "a abcdefghijklm no", 0, []string{"a", "abcdefghij", "klm no"}},
		{"no spaces", "日本語の文章には空白がありません", 0, []string{"日本語の文章には空白", "がありません"}},
	} {
		var got []string
		for _, l := range wrapLines(tc.text, tc.from, fits) {
			got = append(got, tc.text[l.start:l.end])
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// Even a character that does not fit gets a line, rather than none.
	if got := wrapLines("ab", 0, func(string) bool { return false }); len(got) != 2 || got[1] != (textLine{1, 2}) {
		t.Errorf("nothing fits: %v", got)
	}
}

func TestOverlayCancelHover(t *testing.T) {
	o, _ := newTestOverlay(t, config.OverlayMinimal)
	o.SetState(OverlayRecording, time.Now())
	r := test.WidgetRenderer(o.cancel).(*cancelRenderer)
	o.cancel.MouseIn(nil)
	if r.c.a.StrokeColor != overlayInk {
		t.Error("the cross should brighten under the pointer")
	}
	o.cancel.MouseOut()
	if r.c.a.StrokeColor != overlayDim {
		t.Error("the cross should dim again")
	}
	if got := o.cancel.MinSize(); got != fyne.NewSquareSize(overlayButton) {
		t.Errorf("button %v", got)
	}
}
