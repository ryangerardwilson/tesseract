package display

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Settle is how long Watch waits after an event before it applies. A burst
// of events is applied once, and a renumbering that comes with a reload is
// read before the pin is stated again.
const Settle = 250 * time.Millisecond

// EventSocket is Hyprland's socket2 for the running compositor.
func EventSocket() (string, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	signature := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if runtime == "" || signature == "" {
		return "", errors.New("XDG_RUNTIME_DIR and HYPRLAND_INSTANCE_SIGNATURE must be set to watch Hyprland")
	}
	return filepath.Join(runtime, "hypr", signature, ".socket2.sock"), nil
}

// Watch applies the pin or the default mirror once it is connected to the
// event socket, and again, settle after the event, on monitoradded,
// monitorremoved, and configreloaded: a reload drops every rule Apply
// stated. It follows the pinned workspace through changeworkspaceid. A
// failed apply is written to log and the watch goes on. Watch returns when
// Hyprland closes the socket.
func (d Display) Watch(socket string, settle time.Duration, log io.Writer) error {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	events := make(chan string)
	go readEvents(conn, events, done)

	d.apply(log)
	var due <-chan time.Time
	for {
		select {
		case event, open := <-events:
			if !open {
				return errors.New("hyprland closed its event socket")
			}
			if d.heed(event, log) {
				due = time.After(settle)
			}
		case <-due:
			due = nil
			d.apply(log)
		}
	}
}

func readEvents(conn net.Conn, events chan<- string, done <-chan struct{}) {
	defer close(events)
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		select {
		case events <- scanner.Text():
		case <-done:
			return
		}
	}
}

func (d Display) apply(log io.Writer) {
	if err := d.Apply(); err != nil {
		fmt.Fprintln(log, err)
	}
}

// heed reports whether event calls for another apply.
func (d Display) heed(event string, log io.Writer) bool {
	name, data, _ := strings.Cut(event, ">>")
	switch name {
	case "monitoradded", "monitorremoved", "configreloaded":
		return true
	case "changeworkspaceid":
		from, to, _ := strings.Cut(data, ",")
		old, oldErr := strconv.Atoi(from)
		id, idErr := strconv.Atoi(to)
		if oldErr != nil || idErr != nil {
			return false
		}
		moved, err := d.Renumber(old, id)
		if err != nil {
			fmt.Fprintln(log, err)
		}
		return moved
	}
	return false
}
