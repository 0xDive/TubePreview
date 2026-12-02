package httpapi

import (
	"strconv"
	"strings"
)

func responseLanguage(header string) string {
	best := "en"
	weight := 0.0
	for _, part := range strings.Split(header, ",") {
		lang, params, _ := strings.Cut(strings.ToLower(strings.TrimSpace(part)), ";")
		lang, _, _ = strings.Cut(lang, "-")
		if lang != "ru" && lang != "en" {
			continue
		}
		q := 1.0
		if params != "" {
			var err error
			q, err = strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(params), "q="), 64)
			if err != nil || q > 1 {
				continue
			}
		}
		if q > weight {
			weight = q
			best = lang
		}
	}
	return best
}

var russianErrors = map[string]string{
	"database_unavailable":      "Хранилище недоступно.",
	"invalid video request":     "Некорректный запрос проверки ссылки.",
	"invalid scan request":      "Некорректный запрос поиска.",
	"another scan is running":   "Другой поиск уже выполняется.",
	"history unavailable":       "История поиска недоступна.",
	"asset not found":           "Обложка не найдена.",
	"endpoint not found":        "Такого адреса API нет.",
	"cross-site request denied": "Запрос с другого сайта запрещён.",
	"scan not found":            "Поиск не найден.",
	"scan unavailable":          "Результат поиска недоступен.",
	"input is too long":         "Ссылка слишком длинная.",
	"enter a YouTube video URL or an 11-character video ID": "Введите ссылку на YouTube или ID видео из 11 символов.",
	"unsupported YouTube video URL":                         "Этот формат ссылки YouTube не поддерживается.",
	"invalid locale code":                                   "Некорректный код языка.",
	"mode must be quick or deep":                            "Режим поиска должен быть quick или deep.",
}
