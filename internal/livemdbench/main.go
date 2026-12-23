// Command livemdbench measures what a window with a livemd editor costs
// while nobody types: how long it takes to open, its memory, and the time,
// wakeups and energy it takes from the processor, on macOS. How long a key
// takes to show is internal/inputlatency's to tell (-mode md-type).
//
//	go run ./internal/livemdbench [-runs 2] [-for 5s] [-show blank,short,long]
//
// Each run is a process of its own, with a window shown without activating
// the app but drawn active, so that its caret blinks as while one writes.
// blank is a window without an editor: what the framework alone costs.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// figures are a run's: opening in milliseconds, memory in MiB
// while the caret blinks, once still and at most, and, with
// the caret blinking and with the window still, frames and wakeups a
// second, processor time in percent of a core,
// power in milliwatts, and the window server's processor time, which other
// apps' windows take part of.
type figures struct {
	open, memory, idle, peak                                float64
	blinkFrames, blinkWakes, blinkCPU, blinkMW, blinkServer float64
	stillFrames, stillWakes, stillCPU, stillMW, stillServer float64
}

func (f *figures) values() []*float64 {
	return []*float64{&f.open, &f.memory, &f.idle, &f.peak, &f.blinkFrames, &f.blinkWakes, &f.blinkCPU, &f.blinkMW, &f.blinkServer, &f.stillFrames, &f.stillWakes, &f.stillCPU, &f.stillMW, &f.stillServer}
}

func (f figures) String() string {
	return fmt.Sprintf("open %4.0f ms  memory %5.1f MiB (still %5.1f, peak %5.1f) | caret blinking: %4.1f frames/s %5.1f wakeups/s %5.2f%% CPU %6.2f mW, window server %4.1f%% | still: %4.1f frames/s %5.1f wakeups/s %5.2f%% CPU %6.2f mW, window server %4.1f%%",
		f.open, f.memory, f.idle, f.peak, f.blinkFrames, f.blinkWakes, f.blinkCPU, f.blinkMW, f.blinkServer, f.stillFrames, f.stillWakes, f.stillCPU, f.stillMW, f.stillServer)
}

const startVar = "LIVEMDBENCH_START"

func main() {
	runs := flag.Int("runs", 2, "how many runs of each")
	span := flag.Duration("for", 5*time.Second, "how long to measure each state")
	show := flag.String("show", "blank,short,long", "what the windows show: blank, short, long, separated by commas")
	child := flag.String("run", "", "measure this in this process, printing its figures")
	flag.Parse()
	if *child != "" {
		start, _ := strconv.ParseInt(os.Getenv(startVar), 10, 64)
		f, err := measure(*child, *span, time.Unix(0, start))
		if err != nil {
			fail(err)
		}
		for _, v := range f.values() {
			fmt.Printf("%.4f ", *v)
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	for what := range strings.SplitSeq(*show, ",") {
		var all []figures
		for range *runs {
			cmd := exec.Command(self, "-run", what, "-for", span.String())
			cmd.Stderr = os.Stderr
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", startVar, time.Now().UnixNano()))
			out, err := cmd.Output()
			if err != nil {
				fail(err)
			}
			var f figures
			fields := strings.Fields(string(out))
			if len(fields) != len(f.values()) {
				fail(fmt.Errorf("no figures in %q", out))
			}
			for i, v := range f.values() {
				if *v, err = strconv.ParseFloat(fields[i], 64); err != nil {
					fail(err)
				}
			}
			fmt.Printf("%-5s        %s\n", what, f)
			all = append(all, f)
		}
		fmt.Printf("%-5s median %s\n", what, median(all))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "livemdbench:", err)
	os.Exit(1)
}

func median(all []figures) figures {
	var m figures
	for i, v := range m.values() {
		var xs []float64
		for _, f := range all {
			xs = append(xs, *f.values()[i])
		}
		slices.Sort(xs)
		*v = (xs[(len(xs)-1)/2] + xs[len(xs)/2]) / 2
	}
	return m
}

// text returns Markdown of about n runes, as a novel is.
func text(n int) string {
	var b strings.Builder
	for i, k := 0, 0; k < n; i++ {
		p := "他抬起头，看见**远处的灯火**一点点亮起来，像是有人在*很慢很慢地*说话。风从河面上吹过来，带着潮湿的气味，谁也没有再开口。\n\n"
		if i%60 == 0 {
			p = fmt.Sprintf("## 第%d章\n\n", i/60+1)
		}
		b.WriteString(p)
		k += len([]rune(p))
	}
	return b.String()
}
