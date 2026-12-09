package config

import (
	"log/slog"
	"os"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// InitLog 按 LOG_LEVEL 初始化全局 JSON 日志，并写入滚动日志文件。
func InitLog() {
	level := slog.LevelInfo
	if strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_LEVEL")), "debug") {
		level = slog.LevelDebug
	}

	lumberjackLogger := &lumberjack.Logger{
		Filename:   "/gopan/logs/go_pan.log",
		MaxSize:    50,
		MaxBackups: 10,
		MaxAge:     10,
		Compress:   true,
		LocalTime:  true,
	}

	opts := &slog.HandlerOptions{

		Level:       level,
		AddSource:   false,
		ReplaceAttr: replaceAttr,
	}

	handler := slog.NewJSONHandler(lumberjackLogger, opts)

	slog.SetDefault(slog.New(handler))
}

// replaceAttr 自定义日志属性的输出格式。
func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	//TODO
	if a.Key == slog.TimeKey {
		a.Value = slog.StringValue(a.Value.Time().Format("2006-01-02 15:04:05.000"))
	}
	return a
}
