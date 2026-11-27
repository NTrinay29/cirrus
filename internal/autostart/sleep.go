package autostart

import "time"

func sleepMinutes(n int) { time.Sleep(time.Duration(n) * time.Minute) }
