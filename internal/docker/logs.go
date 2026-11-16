package docker

import (
	"bufio"
	"context"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
)

const logFlushEvery = 100 * time.Millisecond // batch lines to avoid one UI update per line

// FollowLogs streams a container's logs, starting with the last tail lines,
// and calls emit with batches of new lines. It returns when the stream ends
// (e.g. the container stopped), ctx is cancelled, or emit returns false.
// A nil error means the stream ended normally.
func (c *Client) FollowLogs(ctx context.Context, id, tail string, emit func([]LogLine) bool) error {
	// TTY containers stream raw output; only non-TTY streams are multiplexed
	// with stdcopy headers.
	inspect, err := c.cli.ContainerInspect(ctx, id)
	if err != nil {
		return err
	}
	rc, err := c.cli.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Follow:     true,
		Tail:       tail,
	})
	if err != nil {
		return err
	}
	defer rc.Close()

	// Demultiplex into a pipe so stdout and stderr lines keep their order.
	// Closing the reader on return unblocks the copier if it is mid-write.
	pr, pw := io.Pipe()
	defer pr.Close()
	go func() {
		var err error
		if inspect.Config != nil && inspect.Config.Tty {
			_, err = io.Copy(pw, rc)
		} else {
			_, err = stdcopy.StdCopy(pw, pw, rc)
		}
		pw.CloseWithError(err)
	}()

	lines := make(chan string)
	scanErr := make(chan error, 1)
	go func() {
		defer close(lines)
		r := bufio.NewReaderSize(pr, 64*1024)
		for {
			line, err := readLine(r)
			if line != "" {
				select {
				case lines <- line:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					scanErr <- err
				}
				return
			}
		}
	}()

	ticker := time.NewTicker(logFlushEvery)
	defer ticker.Stop()
	var batch []LogLine
	flush := func() bool {
		if len(batch) == 0 {
			return true
		}
		ok := emit(batch)
		batch = nil
		return ok
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case line, ok := <-lines:
			if !ok {
				flush()
				select {
				case err := <-scanErr:
					return err
				default:
					return nil
				}
			}
			line = strings.TrimRight(line, "\r")
			if line != "" {
				batch = append(batch, parseLogLine(line))
			}
		case <-ticker.C:
			if !flush() {
				return nil
			}
		}
	}
}

// readLine reads up to the next newline. A line longer than r's buffer is cut
// to that length; far more than fits on a screen.
func readLine(r *bufio.Reader) (string, error) {
	chunk, err := r.ReadSlice('\n')
	line := string(chunk)
	for err == bufio.ErrBufferFull {
		_, err = r.ReadSlice('\n')
	}
	return strings.TrimSuffix(line, "\n"), err
}

// parseLogLine splits the RFC3339Nano timestamp Docker prefixes to each line
// when Timestamps is requested.
func parseLogLine(line string) LogLine {
	if ts, text, ok := strings.Cut(line, " "); ok {
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			return LogLine{Timestamp: t.Local().Format("15:04:05"), Text: text}
		}
	}
	return LogLine{Timestamp: "--:--:--", Text: line}
}
