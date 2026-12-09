package observability

import (
	"io"
	"log/slog"
	"os"
)

// ConfigureLogging installs JSON logging on stdout. slog.SetDefault also routes
// the standard library logger through the same handler.
func ConfigureLogging(serviceName string) {
	slog.SetDefault(newJSONLogger(os.Stdout, serviceName))
}

func newJSONLogger(output io.Writer, serviceName string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil)).With("service.name", serviceName)
}
