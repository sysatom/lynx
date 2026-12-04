package partials

import (
	"context"
	"io"

	"github.com/a-h/templ"
)

// RenderTo writes a component to w (useful in tests).
func RenderTo(ctx context.Context, w io.Writer, component templ.Component) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return component.Render(ctx, w)
}
