// Package bootanim contient le minutage de l'animation de démarrage façon Mac :
// écran noir, logo, barre de progression, puis fondu vers le bureau pendant que la
// barre des menus et le Dock glissent à l'écran. Il ne dépend pas de Windows.
package bootanim

import "time"

// Les moments clés, depuis le début de l'animation.
const (
	LogoIn    = 400 * time.Millisecond  // le logo est entièrement apparu
	BarShow   = 700 * time.Millisecond  // la barre de progression apparaît
	BarShown  = 900 * time.Millisecond  // … et commence à se remplir
	BarFull   = 3500 * time.Millisecond // la barre est pleine
	FadeStart = 3700 * time.Millisecond // le noir commence à s'effacer
	SlideFrom = 3800 * time.Millisecond // la barre des menus et le Dock entrent
	FadeEnd   = 4400 * time.Millisecond
	Total     = 4500 * time.Millisecond
)

// Frame est l'état de l'animation à un instant donné.
type Frame struct {
	Logo     float64 // opacité du logo, 0 à 1
	Bar      float64 // opacité de la barre de progression, 0 à 1
	Progress float64 // remplissage de la barre, 0 à 1
	Cover    float64 // opacité de l'écran noir, 1 puis 0
	Slide    float64 // barre des menus et Dock : 1 hors de l'écran, 0 en place
	Done     bool
}

// La progression d'un Mac n'est pas régulière : elle avance vite, hésite, puis termine.
var keys = []struct {
	at time.Duration
	v  float64
}{
	{BarShown, 0},
	{1350 * time.Millisecond, 0.22},
	{1900 * time.Millisecond, 0.31},
	{2500 * time.Millisecond, 0.64},
	{2950 * time.Millisecond, 0.73},
	{BarFull, 1},
}

// ramp va de 0 (à from) à 1 (à to).
func ramp(t, from, to time.Duration) float64 {
	if t <= from {
		return 0
	}
	if t >= to {
		return 1
	}
	return float64(t-from) / float64(to-from)
}

func progress(t time.Duration) float64 {
	if t <= keys[0].at {
		return 0
	}
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		if t < b.at {
			k := ramp(t, a.at, b.at)
			k = k * k * (3 - 2*k) // départ et arrivée en douceur
			return a.v + (b.v-a.v)*k
		}
	}
	return 1
}

// At donne l'état de l'animation après la durée t.
func At(t time.Duration) Frame {
	s := 1 - ramp(t, SlideFrom, Total)
	return Frame{
		Logo:     ramp(t, 0, LogoIn),
		Bar:      ramp(t, BarShow, BarShown),
		Progress: progress(t),
		Cover:    1 - ramp(t, FadeStart, FadeEnd),
		Slide:    s * s * s, // arrivée ralentie
		Done:     t >= Total,
	}
}
