package store

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Stars76/Xi/internal/dateutil"
)

func TestWeekdaysInTheFile(t *testing.T) {
	for in, want := range map[string][]int{
		`[5,1,3,1]`:         {1, 3, 5},
		`[1,2,3,4,5,6,7]`:   nil, // every day
		`[0,8,-1,2]`:        {2},
		`[]`:                nil,
		`null`:              nil,
		`"1"`:               nil,
		`[1,"2"]`:           {1},
		`[6,7,6,7,6,7,6,7]`: {6, 7},
	} {
		vr := ValidateValue(KeyDaily, json.RawMessage(`{"tasks":[{"id":"d1","title":"写周报","weekdays":`+in+`}]}`))
		var cfg DailyConfig
		if err := json.Unmarshal(vr.Raw, &cfg); !vr.OK || err != nil || len(cfg.Tasks) != 1 {
			t.Fatalf("%s: %+v", in, vr)
		}
		if got := cfg.Tasks[0]; !reflect.DeepEqual(got.Weekdays, want) || got.Title != "写周报" {
			t.Errorf("%s became %v, want %v", in, got.Weekdays, want)
		}
	}
}

func TestMonthDaysInTheFile(t *testing.T) {
	for in, want := range map[string]dateutil.Repeat{
		`"monthDay":15`:                    {MonthDay: 15},
		`"monthDay":31,"weekdays":[1]`:     {MonthDay: 31},
		`"monthDay":32,"weekdays":[1]`:     {Weekdays: []int{1}},
		`"monthDay":"15"`:                  {},
		`"weekdays":[2],"from":"2026-9-5"`: {Weekdays: []int{2}, From: "2026-09-05"},
		`"weekdays":[2],"from":"someday"`:  {Weekdays: []int{2}},
	} {
		vr := ValidateValue(KeyDaily, json.RawMessage(`{"tasks":[{"id":"d1","title":"交房租",`+in+`}]}`))
		var cfg DailyConfig
		if err := json.Unmarshal(vr.Raw, &cfg); !vr.OK || err != nil || len(cfg.Tasks) != 1 {
			t.Fatalf("%s: %+v", in, vr)
		}
		if got := cfg.Tasks[0].Repeat; !reflect.DeepEqual(got, want) {
			t.Errorf("%s became %+v, want %+v", in, got, want)
		}
	}
}

func TestPlansInTheFile(t *testing.T) {
	vr := ValidateValue(KeyTimerPrefs, json.RawMessage(`{"plans":[
		{"key":"deep","name":" 写作 ","rounds":3,"focus":50,"short":10,"long":0},
		{"key":"nobody","name":"没有这个","rounds":3,"focus":50,"short":10,"long":0},
		{"key":"sprint","name":"","rounds":3,"focus":50,"short":10,"long":0},
		{"key":"classic","name":"标准番茄","rounds":0,"focus":1000,"short":-5,"long":-5}
	]}`))
	var p TimerPrefs
	if err := json.Unmarshal(vr.Raw, &p); !vr.OK || err != nil {
		t.Fatalf("%+v", vr)
	}
	want := []PlanDef{
		{Key: "deep", Name: "写作", Rounds: 3, Focus: 50, Short: 10},
		{Key: "classic", Name: "标准番茄", Rounds: 1, Focus: 180, Short: 1},
	}
	if !reflect.DeepEqual(p.Plans, want) {
		t.Errorf("plans = %+v, want %+v", p.Plans, want)
	}
	if vr = ValidateValue(KeyTimerPrefs, json.RawMessage(`{"plans":"none","sound":false}`)); !vr.OK || len(vr.Repaired) != 1 {
		t.Errorf("unreadable plans: %+v", vr)
	}
}
