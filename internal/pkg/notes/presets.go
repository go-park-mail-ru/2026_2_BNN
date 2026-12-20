package notes

import "github.com/samber/lo"

type Preset struct {
	ID    string
	Label string
}

var IconPresets = []Preset{
	{"file", "файл"},
	{"heart", "сердце"},
	{"important", "важно"},
	{"check", "готово"},
	{"dumbbell", "спорт"},
	{"palette", "рисование"},
	{"clapperboard", "кино"},
	{"music", "музыка"},
	{"book", "чтение"},
	{"camera", "фото"},
	{"gamepad", "игры"},
	{"chef-hat", "кулинария"},
}

var CoverPresets = []Preset{
	{"lagoon", "лагуна"},
	{"dunes", "дюны"},
	{"arches", "арки"},
	{"pebbles", "галька"},
	{"ribbon", "лента"},
	{"terraces", "террасы"},
	{"tide", "прилив"},
	{"halo", "ореол"},
	{"folds", "складки"},
	{"islands", "острова"},
	{"vault", "свод"},
	{"petals", "лепестки"},
}

var PaletteColors = []Preset{
	{"#73B0FFFF", "голубой"},
	{"#5CC9A7FF", "мятный"},
	{"#8BCF6AFF", "зелёный"},
	{"#F5C451FF", "жёлтый"},
	{"#FF9F5AFF", "оранжевый"},
	{"#F47C7CFF", "коралловый"},
	{"#F28FC5FF", "розовый"},
	{"#A98BF0FF", "сиреневый"},
	{"#9AA8BAFF", "серый"},
}

func HasPreset(list []Preset, id string) bool {
	return lo.ContainsBy(list, func(p Preset) bool { return p.ID == id })
}
