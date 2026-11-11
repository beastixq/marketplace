package techui

import (
	"context"
	"io"
	"log/slog"

	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	ui "github.com/beastixq/marketplace/internal/techui"
)

type Component struct{ app *ui.App }

func New(client *client.Client, in io.Reader, out io.Writer, logger *slog.Logger) *Component {
	return &Component{app: ui.New(client, in, out, logger)}
}
func (c *Component) Run(ctx context.Context) error { return c.app.Run(ctx) }
