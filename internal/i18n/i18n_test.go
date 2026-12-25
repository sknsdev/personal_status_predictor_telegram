// Тесты человеческих текстов индекса: MoodLine и FactorExplain.
package i18n

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMoodLineBoundaries(t *testing.T) {
	cases := []struct {
		lang  string
		score float64
		want  string
	}{
		// RU границы диапазонов
		{"ru", 100, "Отличный день — живи на полную!"},
		{"ru", 90, "Отличный день — живи на полную!"},
		{"ru", 89.9, "Хороший день, всё идёт своим чередом."},
		{"ru", 75, "Хороший день, всё идёт своим чередом."},
		{"ru", 74.9, "Ровный день, без сюрпризов."},
		{"ru", 60, "Ровный день, без сюрпризов."},
		{"ru", 59.9, "День так себе — поберегите силы."},
		{"ru", 45, "День так себе — поберегите силы."},
		{"ru", 44.9, "Тяжёлый день — сбавьте обороты."},
		{"ru", 30, "Тяжёлый день — сбавьте обороты."},
		{"ru", 29.9, "Очень трудный день — берегите себя."},
		{"ru", 0, "Очень трудный день — берегите себя."},
		// EN границы
		{"en", 90, "A great day — live it fully!"},
		{"en", 89.9, "A good day, everything on track."},
		{"en", 74.9, "An even, steady day."},
		{"en", 59.9, "So-so day — take it easy."},
		{"en", 44.9, "A heavy day — slow down."},
		{"en", 29.9, "A rough day — self-care first."},
	}
	for _, tc := range cases {
		if got := MoodLine(tc.lang, tc.score); got != tc.want {
			t.Errorf("MoodLine(%q, %.1f) = %q, want %q", tc.lang, tc.score, got, tc.want)
		}
	}
}

func TestFactorExplain(t *testing.T) {
	ids := []string{
		"pressure_deviation", "pressure_trend", "cold", "heat", "dry_air",
		"humid_air", "wind", "uv", "short_daylight", "precipitation",
		"air_quality", "pm2_5", "pollen", "geomagnetic_kp", "solar_xray",
		"seismic", "smoke",
	}
	for _, lang := range []string{"ru", "en"} {
		for _, id := range ids {
			if got := FactorExplain(lang, id); got == "" {
				t.Errorf("FactorExplain(%q, %q) is empty", lang, id)
			} else if n := utf8.RuneCountInString(got); n > 90 {
				t.Errorf("FactorExplain(%q, %q) too long (%d chars): %q", lang, id, len(got), got)
			}
		}
	}
	// неизвестный id — пустая строка
	if got := FactorExplain("ru", "no_such_factor"); got != "" {
		t.Errorf("FactorExplain for unknown id = %q, want empty", got)
	}
	// Norm-производные языки ведут к RU
	if got := FactorExplain("uk", "cold"); got == "" || got != FactorExplain("ru", "cold") {
		t.Errorf("FactorExplain(uk) = %q, want ru variant", got)
	}
}

func TestLinkCatalogCompleteness(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		T := Get(lang)
		for name, v := range map[string]string{
			"LinkUsage":      T.LinkUsage,
			"LinkInvalid":    T.LinkInvalid,
			"LinkSuccessHdr": T.LinkSuccessHdr,
			"LinkSuccess":    T.LinkSuccess,
		} {
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s: %s is empty", lang, name)
			}
		}
		if !strings.Contains(T.HelpBody, "/link") {
			t.Errorf("%s: HelpBody lacks /link:\n%s", lang, T.HelpBody)
		}
		if !strings.Contains(T.HelpBody, "PSP") {
			t.Errorf("%s: HelpBody lacks existing-account hint:\n%s", lang, T.HelpBody)
		}
	}
}
