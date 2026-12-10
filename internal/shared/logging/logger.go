package logging

import (
	"io"
	"log/slog"
)

const (
	KeyGroup         = "group"
	KeyMessageID     = "message_id"
	KeyCommand       = "command"
	KeySignal        = "signal"
	KeyNumbers       = "numbers"
	KeyDelimiter     = "delimiter"
	KeyRefusedNumber = "refused_number"
	KeyRule          = "rule"
	KeyReplyKey      = "key"
	KeyStatus        = "status"
	KeyMessage       = "message"
	KeyError         = "error"
)

type Format string

const (
	Text Format = "text"
	JSON Format = "json"
)

type Options struct {
	Level  slog.Leveler
	Format Format
	Group  string
}

func New(w io.Writer, opts Options) *slog.Logger {
	if w == nil {
		return Discard()
	}
	handlerOpts := &slog.HandlerOptions{Level: opts.Level}
	var handler slog.Handler
	switch opts.Format {
	case JSON:
		handler = slog.NewJSONHandler(w, handlerOpts)
	default:
		handler = slog.NewTextHandler(w, handlerOpts)
	}
	logger := slog.New(handler)
	if opts.Group != "" {
		return logger.With(KeyGroup, opts.Group)
	}
	return logger
}

func Discard() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func ForGroup(base *slog.Logger, group string) *slog.Logger {
	if base == nil {
		base = Discard()
	}
	if group == "" {
		return base
	}
	return base.With(KeyGroup, group)
}
