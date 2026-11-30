package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junnam586/goguma/internal/ipc"
	"github.com/junnam586/goguma/internal/model"
	"github.com/junnam586/goguma/internal/render"
)

func TestAwakeChecksExtendCapabilityBeforeSending(t *testing.T) {
	for _, tc := range []struct {
		name         string
		capabilities []string
		arg          string
		refuse       bool
	}{
		{"old daemon", nil, "+30m", true},
		{"unrelated capability", []string{model.CapabilityKeepDisplayAwake}, "+30m", true},
		{"supported", []string{model.CapabilityKeepAwakeExtend}, "+30m", false},
		{"plain start stays compatible", nil, "30m", false},
		{"stop stays compatible", nil, "off", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Unix socket paths on macOS must be short, unlike the default
			// deeply nested per-test directory under /var/folders.
			dir, err := os.MkdirTemp("/tmp", "goguma-awake-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			requests := make(chan ipc.KeepAwakeReq, 1)
			srv, err := ipc.Listen(filepath.Join(dir, "d.sock"), 0o600,
				func(_ context.Context, op ipc.Op, payload json.RawMessage) (any, error) {
					switch op {
					case ipc.OpStatus:
						// Omitting the field reproduces an old daemon, not
						// merely a daemon advertising an empty list.
						return model.Status{SchemaVersion: 1, Capabilities: tc.capabilities}, nil
					case ipc.OpKeepAwake:
						var req ipc.KeepAwakeReq
						if err := json.Unmarshal(payload, &req); err != nil {
							return nil, err
						}
						requests <- req
						until := time.Now().Add(req.For.D())
						return ipc.KeepAwakeResp{Active: req.For > 0, Until: &until}, nil
					default:
						return nil, fmt.Errorf("unexpected operation %s", op)
					}
				})
			if err != nil {
				t.Fatal(err)
			}
			bg, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- srv.Serve(bg) }()
			t.Cleanup(func() {
				cancel()
				_ = srv.Close()
				<-done
			})
			ctx := &Context{Socket: filepath.Join(dir, "d.sock"), Out: render.NewPlain(io.Discard)}
			err = cmdAwake.Run(ctx, []string{tc.arg})
			if tc.refuse {
				if err == nil || !strings.Contains(err.Error(), "does not support adding time") || !strings.Contains(err.Error(), "restart") {
					t.Fatalf("old daemon refusal = %v, want clear support and restart guidance", err)
				}
				select {
				case req := <-requests:
					t.Fatalf("unsupported keep-awake request was sent: %+v", req)
				default:
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case req := <-requests:
				want, extend, err := parseAwakeArg(tc.arg)
				if err != nil || req.For.D() != want || req.Extend != extend {
					t.Fatalf("request = %+v, want duration %s, extend %v", req, want, extend)
				}
			default:
				t.Fatal("supported request was not sent")
			}
		})
	}
}
