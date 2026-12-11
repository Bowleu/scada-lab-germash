package main

import (
	"fmt"
	"strings"
)

func Evaluate(prev State, v float64, l Limits) State {
	if l.AlarmValue != nil {
		if v == *l.AlarmValue {
			return Alarm
		}
		return Normal
	}

	above := func(limit *float64, active bool) bool {
		return limit != nil && (v >= *limit || (active && v > *limit-l.Deadband))
	}
	below := func(limit *float64, active bool) bool {
		return limit != nil && (v <= *limit || (active && v < *limit+l.Deadband))
	}
	switch {
	case above(l.HiHi, prev == HiHi):
		return HiHi
	case above(l.Hi, prev == Hi || prev == HiHi):
		return Hi
	case below(l.LoLo, prev == LoLo):
		return LoLo
	case below(l.Lo, prev == Lo || prev == LoLo):
		return Lo
	default:
		return Normal
	}
}

func Message(desc, unit string, s State, v float64, l Limits) string {
	value := strings.TrimSpace(fmt.Sprintf("%.1f %s", v, unit))
	switch {
	case s == HiHi && l.HiHi != nil:
		return fmt.Sprintf("%s: АВАРИЯ, превышен предел HH=%.1f (%s)", desc, *l.HiHi, value)
	case s == Hi && l.Hi != nil:
		return fmt.Sprintf("%s: превышен предел H=%.1f (%s)", desc, *l.Hi, value)
	case s == LoLo && l.LoLo != nil:
		return fmt.Sprintf("%s: АВАРИЯ, ниже предела LL=%.1f (%s)", desc, *l.LoLo, value)
	case s == Lo && l.Lo != nil:
		return fmt.Sprintf("%s: ниже предела L=%.1f (%s)", desc, *l.Lo, value)
	case s == Alarm:
		return desc + ": АВАРИЯ"
	case s == Normal:
		return fmt.Sprintf("%s: возврат в норму (%s)", desc, value)
	default:
		return fmt.Sprintf("%s: %s (%s)", desc, s, value)
	}
}
