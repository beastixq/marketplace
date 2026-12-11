package mail_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/beastixq/marketplace/internal/adapter/mail"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/stretchr/testify/require"
)

func TestSendCodeStopsWhenRelayDoesNotRespond(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		cancel  bool
	}{
		{"configured timeout", 100 * time.Millisecond, false},
		{"request cancellation", 10 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			accepted := make(chan net.Conn, 1)
			go func() {
				conn, _ := listener.Accept()
				accepted <- conn
			}()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			mailer := mail.NewSMTP(listener.Addr().String(), "p1@example.test", tc.timeout)
			result := make(chan error, 1)
			go func() {
				result <- mailer.SendCode(ctx, "u1@example.test", d.LoginChallenge, "r1", "000000", time.Now().Add(time.Minute))
			}()
			select {
			case conn := <-accepted:
				require.NotNil(t, conn)
				defer conn.Close()
			case <-time.After(2 * time.Second):
				t.Fatal("SMTP connection was not accepted")
			}
			if tc.cancel {
				cancel()
			}
			select {
			case err := <-result:
				require.Error(t, err)
			case <-time.After(2 * time.Second):
				t.Fatal("SMTP call did not stop")
			}
		})
	}
}
