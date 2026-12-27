package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMapWMOCode(t *testing.T) {
	cases := map[int]string{
		0:  "clear",
		3:  "clear",
		45: "fog",
		48: "fog",
		51: "rain",
		63: "rain",
		80: "rain",
		71: "snow",
		86: "snow",
		95: "storm",
		99: "storm",
	}
	for code, want := range cases {
		if got := MapWMOCode(code); got != want {
			t.Fatalf("MapWMOCode(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestSkyIsNamedAsPeopleDo(t *testing.T) {
	names := map[string]bool{"晴": true, "多云": true, "阴": true, "雾": true, "毛毛雨": true, "冻雨": true, "小雨": true,
		"中雨": true, "大雨": true, "阵雨": true, "小雪": true, "中雪": true, "大雪": true, "阵雪": true, "飞雪": true, "雷雨": true}
	for _, code := range []int{0, 1, 2, 3, 45, 48, 51, 53, 55, 56, 57, 61, 63, 65, 66, 67, 71, 73, 75, 77, 80, 81, 82, 85, 86, 95, 96, 99} {
		if got := Sky(code); !names[got] {
			t.Errorf("Sky(%d) = %q", code, got)
		}
	}
	if Sky(3) != "阴" || Sky(0) != "晴" || Sky(95) != "雷雨" {
		t.Errorf("overcast %q, clear %q, thunder %q", Sky(3), Sky(0), Sky(95))
	}
}

func TestGeocodeAndFetchCurrent(t *testing.T) {
	geoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "杭州" {
			t.Errorf("unexpected city query: %s", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"results":[{"name":"杭州","admin1":"浙江","country":"中国","latitude":30.2741,"longitude":120.1551}]}`))
	}))
	defer geoSrv.Close()

	fcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"current":{"weather_code":63,"temperature_2m":18.4}}`))
	}))
	defer fcSrv.Close()

	cl := &Client{
		GeoBaseURL:      geoSrv.URL,
		ForecastBaseURL: fcSrv.URL,
		HTTPClient:      geoSrv.Client(),
	}

	geo, err := cl.Geocode(context.Background(), "杭州")
	if err != nil {
		t.Fatal(err)
	}
	if geo.Name != "杭州 · 浙江" || geo.Lat < 30 || geo.Lon < 120 {
		t.Fatalf("unexpected geo result: %+v", geo)
	}

	cur, err := cl.FetchCurrent(context.Background(), geo.Lat, geo.Lon)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Weather != "rain" || cur.TempC != 18.4 || cur.WMOCode != 63 {
		t.Fatalf("unexpected weather result: %+v", cur)
	}
}
