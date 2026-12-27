package uiapp

import (
	"testing"
)

// Each weather has its own sea: storms move more water, faster, than fog.
func TestWeatherSetsTheSeaMood(t *testing.T) {
	storm, fog := seaMoodFor("storm", 10), seaMoodFor("fog", 10)
	if !(storm.Amp > fog.Amp && storm.Speed > fog.Speed) {
		t.Errorf("storm %+v should be rougher and faster than fog %+v", storm, fog)
	}
	if got, want := seaMoodFor("", 10), seaMoodFor("clear", 10); got != want {
		t.Errorf("unknown weather should fall back to clear: %+v vs %+v", got, want)
	}
	if _, amt := seaSwellAt("fog", 200); amt != 0 {
		t.Error("fog should never bring a swell")
	}
}
