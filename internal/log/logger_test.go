package log

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestLevels(t *testing.T) {
	defer zerolog.SetGlobalLevel(zerolog.GlobalLevel())
	defer func(l zerolog.Logger) { Logger = l }(Logger)

	var buf bytes.Buffer
	for _, tc := range []struct {
		level zerolog.Level
		want  []string
		skip  []string
	}{
		{zerolog.ErrorLevel, []string{"err-msg"}, []string{"warn-msg", "info-msg", "debug-msg"}},
		{zerolog.InfoLevel, []string{"err-msg", "warn-msg", "info-msg"}, []string{"debug-msg"}},
		{zerolog.DebugLevel, []string{"err-msg", "warn-msg", "info-msg", "debug-msg", "nats-debug"}, nil},
	} {
		SetGlobalLevel(tc.level)
		buf.Reset()
		Logger = newLogger(&buf, false)
		Error().Msg("err-msg")
		Warn().Msg("warn-msg")
		Info().Msg("info-msg")
		Debug().Msg("debug-msg")
		wl := With().Str("k", "v").Logger()
		wl.Info().Msg("with-msg")
		MsgLogger().Debugf("nats-%s", "debug")
		out := buf.String()
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("level %s: missing %q in %q", tc.level, w, out)
			}
		}
		for _, s := range tc.skip {
			if strings.Contains(out, s) {
				t.Errorf("level %s: unexpected %q", tc.level, s)
			}
		}
	}
}

func TestMsgLogger(t *testing.T) {
	defer zerolog.SetGlobalLevel(zerolog.GlobalLevel())
	defer func(l zerolog.Logger) { Logger = l }(Logger)
	zerolog.SetGlobalLevel(zerolog.TraceLevel)

	var buf bytes.Buffer
	Logger = newLogger(&buf, false)
	m := MsgLogger()
	m.Noticef("a%d", 1)
	m.Warnf("b%d", 2)
	m.Errorf("c%d", 3)
	m.Debugf("d%d", 4)
	m.Tracef("e%d", 5)
	for _, w := range []string{"a1", "b2", "c3", "d4", "e5", "component=nats"} {
		if !strings.Contains(buf.String(), w) {
			t.Errorf("missing %q in %q", w, buf.String())
		}
	}
}
