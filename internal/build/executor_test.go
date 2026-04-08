package build

import (
	"cms/pkg/mq"
	"errors"
	"fmt"
	"testing"

	gittransport "github.com/go-git/go-git/v5/plumbing/transport"
)

func TestShouldBypassCheckout(t *testing.T) {
	tests := []struct {
		name string
		msg  mq.BuildMessage
		err  error
		want bool
	}{
		{
			name: "local empty repo no commit should bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: true,
		},
		{
			name: "local with commit should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "abc123",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: false,
		},
		{
			name: "remote mode should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "remote",
				CommitHash: "",
			},
			err:  fmt.Errorf("clone failed: %w", gittransport.ErrEmptyRemoteRepository),
			want: false,
		},
		{
			name: "other error should not bypass",
			msg: mq.BuildMessage{
				GitMode:    "local",
				CommitHash: "",
			},
			err:  errors.New("permission denied"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldBypassCheckout(tt.msg, tt.err)
			if got != tt.want {
				t.Fatalf("shouldBypassCheckout() = %v, want %v", got, tt.want)
			}
		})
	}
}

