package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/DeRuina/timberjack"
	"github.com/lmittmann/tint"
)

func NewWithLevel(level slog.Level) *slog.Logger {
	return newLogger(os.Stderr, level, os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" || !stderrIsTerminal())
}

func newLogger(output io.Writer, level slog.Level, noColor bool) *slog.Logger {
	return slog.New(tint.NewTextHandler(output, &tint.Options{
		Level:      level,
		TimeFormat: time.RFC3339,
		NoColor:    noColor,
	}))
}

// OpenRotating sends application logs to Timberjack at the current log level.
func OpenRotating(path string) (io.Closer, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	level := slog.LevelInfo
	if Default.Enabled(context.Background(), slog.LevelDebug) {
		level = slog.LevelDebug
	}
	writer := &timberjack.Logger{Filename: path, MaxSize: 10, MaxBackups: 3, Compress: true}
	Default = newLogger(fallbackWriter{writer}, level, true)
	return writer, nil
}

type fallbackWriter struct{ output io.Writer }

func (w fallbackWriter) Write(p []byte) (int, error) {
	n, err := w.output.Write(p)
	if err != nil {
		// slog ignores write errors. Keep diagnostics visible through stderr.
		_, _ = io.WriteString(os.Stderr, "smart-meter-monitor: log file write failed: "+err.Error()+"\n")
		return os.Stderr.Write(p)
	}
	return n, nil
}

func stderrIsTerminal() bool {
	info, err := os.Stderr.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

var Default = NewWithLevel(slog.LevelInfo)
