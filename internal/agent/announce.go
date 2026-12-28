package agent

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
)

const issueFile = "/run/issue.d/go-astaro.issue"

// Announce writes the address of the console above the login of the machine, with the fingerprint of its certificate,
// until the context ends.
func (a *Agent) Announce(ctx context.Context) {
	have := ""
	for tick := time.NewTicker(10 * time.Second); ; {
		if text, err := a.issue(ctx); err != nil {
			slog.Warn("the text above the login", "err", err)
		} else if text != have {
			if _, err := file(issueFile, text); err != nil {
				slog.Warn("the text above the login", "err", err)
			} else {
				have = text
				_, _ = Linux{}.run("", "agetty", "--reload") // whoever waits for a login shows it now
			}
		}
		select {
		case <-ctx.Done():
			tick.Stop()
			_ = os.Remove(issueFile)
			return
		case <-tick.C:
		}
	}
}

func (a *Agent) issue(ctx context.Context) (string, error) {
	a.mu.Lock()
	s := a.good
	if a.waiting != nil {
		s = a.waiting
	}
	a.mu.Unlock()
	if s == nil {
		return "", nil
	}
	f, err := a.sys.Addresses()
	if err != nil {
		return "", err
	}
	port := s.Document.Index()["console"].Data.(*model.Console).Port
	return issueText(render.ConsoleAddresses(s.Document, f), port, ConsolePrint(ctx, port)), nil
}

func issueText(addresses []string, port uint16, print string) string {
	var b strings.Builder
	b.WriteString("\ngo-astaro\n")
	for _, x := range addresses {
		fmt.Fprintf(&b, "  Console       https://%s\n", net.JoinHostPort(x, fmt.Sprint(port)))
	}
	if print != "" {
		fmt.Fprintf(&b, "  Certificate   SHA-256 %s\n                %s\n", print[:48], print[48:])
	}
	b.WriteString("  No access?    Sign in here as root: go-astaro access reset --help\n\n")
	return b.String()
}

// ConsolePrint asks the console itself: it is the certificate that a browser gets.
func ConsolePrint(ctx context.Context, port uint16) string {
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	// nothing is sent, and the certificate is what is wanted to know
	d := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}
	c, err := d.DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return ""
	}
	defer c.Close()
	sum := sha256.Sum256(c.(*tls.Conn).ConnectionState().PeerCertificates[0].Raw)
	return strings.ReplaceAll(fmt.Sprintf("% X", sum), " ", ":")
}
