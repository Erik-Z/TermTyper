// Command loadtest opens many concurrent SSH sessions against a running
// TermTyper server and reports how many it can hold.
//
//	go run ./loadtest -addr localhost:22222 -conns 50 -hold 5s
//
// Every connection requests a pty of -width x -height cells, runs the shell,
// optionally drives the UI with -keys, holds the session open and counts the
// bytes the server streams back.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type result struct {
	connect time.Duration
	held    time.Duration
	bytes   int
	limited bool
	err     error
}

func main() {
	addr := flag.String("addr", "localhost:22222", "SSH server address")
	conns := flag.Int("conns", 25, "number of concurrent connections")
	ramp := flag.Duration("ramp", 20*time.Millisecond, "delay between opening connections")
	hold := flag.Duration("hold", 3*time.Second, "how long each session stays open")
	width := flag.Int("width", 120, "pty width in cells")
	height := flag.Int("height", 40, "pty height in cells")
	keys := flag.Bool("keys", true, "drive the UI: guest login and open the timer screen")
	user := flag.String("user", "loadtest", "SSH username")
	flag.Parse()

	config := &ssh.ClientConfig{
		User:            *user,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	results := make([]result, *conns)
	var wg sync.WaitGroup

	start := time.Now()
	for i := 0; i < *conns; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = runOne(*addr, config, *width, *height, *hold, *keys)
		}(i)
		time.Sleep(*ramp)
	}
	wg.Wait()
	total := time.Since(start)

	report(results, total, *conns)
}

func runOne(addr string, config *ssh.ClientConfig, width, height int, hold time.Duration, keys bool) result {
	var res result

	begin := time.Now()
	conn, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		res.err = err
		return res
	}
	defer conn.Close()

	sess, err := conn.NewSession()
	if err != nil {
		res.err = err
		return res
	}
	defer sess.Close()

	if err := sess.RequestPty("xterm-256color", height, width, ssh.TerminalModes{}); err != nil {
		res.err = err
		return res
	}

	var counter countingWriter
	sess.Stdout = &counter
	sess.Stderr = &counter
	stdin, err := sess.StdinPipe()
	if err != nil {
		res.err = err
		return res
	}

	if err := sess.Shell(); err != nil {
		res.err = err
		return res
	}
	res.connect = time.Since(begin)

	if keys {
		// Guest login, then open the timer screen.
		for _, keys := range []string{"j", "j", "\r", "\r"} {
			stdin.Write([]byte(keys))
			time.Sleep(120 * time.Millisecond)
		}
		stdin.Write([]byte("the quick brown fox"))
	}

	holdStart := time.Now()
	time.Sleep(hold)
	res.held = time.Since(holdStart)
	res.bytes = counter.count
	res.limited = counter.limited

	return res
}

type countingWriter struct {
	count   int
	limited bool
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.count += len(p)
	if bytes.Contains(p, []byte("rate limit exceeded")) {
		w.limited = true
	}
	return len(p), nil
}

func report(results []result, total time.Duration, conns int) {
	var ok, failed, limited int
	var connects []time.Duration
	var bytesTotal int
	errCounts := map[string]int{}

	for _, r := range results {
		if r.err != nil {
			failed++
			errCounts[r.err.Error()]++
			continue
		}
		if r.limited {
			limited++
			continue
		}
		ok++
		connects = append(connects, r.connect)
		bytesTotal += r.bytes
	}

	sort.Slice(connects, func(i, j int) bool { return connects[i] < connects[j] })

	fmt.Printf("connections: %d served   %d rate limited   %d failed   wall: %s\n", ok, limited, failed, total.Round(time.Millisecond))
	if len(connects) > 0 {
		fmt.Printf("connect time: p50 %s   p95 %s   max %s\n",
			percentile(connects, 50), percentile(connects, 95), connects[len(connects)-1])
	}
	if ok > 0 {
		fmt.Printf("server output: %s total (%.1f KiB per session)\n", humanBytes(bytesTotal), float64(bytesTotal)/float64(ok)/1024)
	}
	for msg, n := range errCounts {
		fmt.Printf("error x%d: %s\n", n, msg)
	}

	if failed > 0 {
		os.Exit(1)
	}
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := (p * len(sorted) / 100)
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx].Round(time.Millisecond)
}

func humanBytes(n int) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := int64(n) / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}
