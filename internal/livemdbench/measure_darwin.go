package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/livemd"
)

// usage is what the process took so far.
type usage struct {
	at           time.Time
	cpu          time.Duration
	wakes        uint64
	energy       uint64 // nanojoules
	memory, peak uint64 // bytes, as Activity Monitor counts them
	frames       int64
	server       time.Duration // the window server's processor time, for every app
}

var (
	frames  atomic.Int64
	pidInfo func(pid, flavor int32, buf *[64]uint64) int32
)

// serverTime is how long the window server ran: it composes the window, and
// fades a caret the system draws.
func serverTime() time.Duration {
	out, err := exec.Command("ps", "-axo", "time=,comm=").Output()
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) == 2 && strings.HasSuffix(f[1], "/WindowServer") {
			var m int
			var s float64
			fmt.Sscanf(f[0], "%d:%f", &m, &s)
			return time.Duration((float64(m)*60 + s) * float64(time.Second))
		}
	}
	return 0
}

func read() (usage, error) {
	// struct rusage_info_v6: a UUID, then these counters by index.
	const uuid, interruptWakes, footprint, maxFootprint, energy = 2, 3, 7, 28, 40
	var b [64]uint64
	if pidInfo(int32(os.Getpid()), 6, &b) != 0 {
		return usage{}, errors.New("proc_pid_rusage failed")
	}
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return usage{}, err
	}
	return usage{at: time.Now(), cpu: time.Duration(ru.Utime.Nano() + ru.Stime.Nano()), wakes: b[uuid+interruptWakes],
		energy: b[uuid+energy], memory: b[uuid+footprint], peak: b[uuid+maxFootprint], frames: frames.Load(), server: serverTime()}, nil
}

// over returns the frames, wakeups, percent of a core and milliwatts a
// second from a to b.
func over(a, b usage) (fps, wakes, cpu, mw, server float64) {
	s := b.at.Sub(a.at).Seconds()
	return float64(b.frames-a.frames) / s, float64(b.wakes-a.wakes) / s, 100 * (b.cpu - a.cpu).Seconds() / s, float64(b.energy-a.energy) / 1e6 / s, 100 * (b.server - a.server).Seconds() / s
}

func measure(show string, span time.Duration, start time.Time) (f figures, err error) {
	var src string
	switch show {
	case "blank":
	case "short":
		src = text(500)
	case "long":
		src = text(1_000_000)
	default:
		return f, fmt.Errorf("unknown content %q", show)
	}
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return f, err
	}
	purego.RegisterLibFunc(&pidInfo, lib, "proc_pid_rusage")
	first := make(chan time.Time, 1)
	var blur func()
	view := func() {
		blur = ui.Current().Blur
		ui.AfterFrame(func() {
			if frames.Add(1) == 1 {
				first <- time.Now()
			}
		})
		fill := style.Of(style.Width(style.Fill), style.Height(style.Fill))
		ui.Column().Style(fill, style.Background(style.Palette.Surface)).Children(func() {
			if show != "blank" {
				livemd.Editor(livemd.NewDocument(src), livemd.Options{FontSize: 16, LineHeight: 1.8, MaxWidth: 640, PaddingX: 32, PaddingY: 48}).Style(fill).Focus()
			}
		})
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "livemdbench", Width: 860, Height: 680, Hidden: true, Content: ui.View(view)})
		w.SetActiveAppearance(true)
		// As the app the user writes in, which App Nap leaves alone.
		sel := objc.RegisterName
		reason := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "measuring\x00")
		objc.ID(objc.GetClass("NSProcessInfo")).Send(sel("processInfo")).Send(sel("beginActivityWithOptions:reason:"), uint64(0x00EFFFFF), reason).Send(sel("retain"))
		// The user's pointer over the window is no part of what it costs.
		objc.ID(w.NativeHandle()).Send(sel("setIgnoresMouseEvents:"), true)
		objc.ID(w.NativeHandle()).Send(sel("orderFrontRegardless"))
		// A window others cover draws nothing, and lets its memory go.
		const floating = 3 // NSFloatingWindowLevel
		objc.ID(w.NativeHandle()).Send(sel("setLevel:"), floating)
		go func() {
			defer mygo.App.Quit()
			select {
			case at := <-first:
				f.open = float64(at.Sub(start).Microseconds()) / 1000
			case <-time.After(10 * time.Second):
				err = errors.New("no frame in 10 s")
				return
			}
			during := func(settle time.Duration) (a, b usage) {
				time.Sleep(settle)
				var e1, e2 error
				a, e1 = read()
				time.Sleep(span)
				b, e2 = read()
				err = errors.Join(err, e1, e2)
				if objc.Send[bool](objc.ID(w.NativeHandle()), sel("isKeyWindow")) {
					err = errors.Join(err, errors.New("the window took the keyboard"))
				}
				const visible = 1 << 1 // NSWindowOcclusionStateVisible
				if objc.Send[uint64](objc.ID(w.NativeHandle()), sel("occlusionState"))&visible == 0 {
					err = errors.Join(err, errors.New("the window was covered: run it again"))
				}
				return a, b
			}
			a, b := during(5 * time.Second) // opening is over
			f.memory = float64(b.memory) / (1 << 20)
			f.blinkFrames, f.blinkWakes, f.blinkCPU, f.blinkMW, f.blinkServer = over(a, b)
			// Without the focus there is no caret, and nothing else moves.
			mygo.RunOnMain(func() { blur() })
			a, b = during(3 * time.Second)
			f.stillFrames, f.stillWakes, f.stillCPU, f.stillMW, f.stillServer = over(a, b)
			f.idle, f.peak = float64(b.memory)/(1<<20), float64(b.peak)/(1<<20)
		}()
	})
	if e := mygo.App.Run(); e != nil {
		return f, e
	}
	return f, err
}
