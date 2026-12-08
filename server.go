package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/certimate-go/certimate/pkg/plugin"
)

type accessConfig struct {
	Recipient string `json:"recipient"`
}

func (*server) Process(ctx context.Context, req *plugin.Request, _ *slog.Logger) (*plugin.Result, error) {
	var access accessConfig
	if req.AccessConfigJSON != "" {
		if err := json.Unmarshal([]byte(req.AccessConfigJSON), &access); err != nil {
			return nil, errors.New("invalid notification access configuration")
		}
	}

	if strings.TrimSpace(access.Recipient) == "" {
		return nil, errors.New("recipient is required")
	}

	if err := notify(ctx, access, req.Notify.Subject, req.Notify.Message); err != nil {
		return nil, err
	}
	return &plugin.Result{Notify: &plugin.NotifyResult{}}, nil
}

func notify(ctx context.Context, access accessConfig, subject, message string) error {
	recipient := strings.TrimSpace(access.Recipient)
	local, domain, found := strings.Cut(recipient, "@")
	if !found || local == "" || domain == "" || strings.ContainsAny(recipient, " \t\r\n") {
		return errors.New("invalid XMPP recipient JID")
	}
	path := os.Getenv("CERTIMATE_NOTIFY_SENDXMPP")
	if path == "" {
		path = "/usr/bin/sendxmpp"
	}
	return runCommand(ctx, path, strings.NewReader(subject+"\n\n"+message), "-t", "--", recipient)
}

func runCommand(ctx context.Context, path string, input io.Reader, args ...string) error {
	if !filepath.IsAbs(path) {
		return errors.New("configure an absolute path to the notification executable on the Certimate host")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	command := exec.CommandContext(ctx, path, args...)
	command.Stdin = input
	command.WaitDelay = time.Second
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("notification command exited with status %d", exit.ExitCode())
		}
		return errors.New("could not run the notification executable")
	}
	return nil
}
