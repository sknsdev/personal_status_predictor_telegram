// Тесты персонального блока с ML-поправкой.
package bot

import (
	"strings"
	"testing"

	"pspbot/internal/api"
	"pspbot/internal/i18n"
)

// TestPersonalBlockML — блок personal объясняет ML-поправку, когда модель
// набрала доверие, и честно сообщает, что учится, пока оценок мало.
func TestPersonalBlockML(t *testing.T) {
	T := i18n.Get("ru")

	// модель с доверием: ml_delta показан с числом дней и словом доверия
	cs := &api.Conditions{Personal: &api.Personal{
		PersonalDayIndex: 81.2, Delta: -3,
		MlDelta: -4.2, MlSamples: 12, MlConfidence: "medium",
	}}
	html := personalBlock("ru", T, cs)
	if !strings.Contains(html, "−4.2") {
		t.Fatalf("ml_delta не показан: %s", html)
	}
	if !strings.Contains(html, "12") || !strings.Contains(html, "среднее") {
		t.Fatalf("нет числа дней/доверия: %s", html)
	}

	// модель учится: честное «N/8» вместо нулевой поправки
	cs2 := &api.Conditions{Personal: &api.Personal{
		PersonalDayIndex: 80, Delta: 0,
		MlSamples: 3, MlConfidence: "none",
	}}
	html2 := personalBlock("ru", T, cs2)
	if !strings.Contains(html2, "3/8") {
		t.Fatalf("нет прогресса обучения 3/8: %s", html2)
	}
	if strings.Contains(html2, "ML-поправка −") {
		t.Fatalf("нулевая поправка не должна рисоваться как число: %s", html2)
	}

	// нет блока — нет и ML-текста
	if personalBlock("ru", T, &api.Conditions{}) != "" {
		t.Fatal("без personal блок должен быть пустым")
	}
}
