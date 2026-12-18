package webui

import "strings"

// Mudlet help is generated for the authenticated account, not for the installed package.
// A hidden or disabled module is not named even when requested directly.
func mudletHelp(target string, can func(string) bool) (string, bool) {
	sections := []struct{ module, text string }{
		{"calendar", `Kalendarz Arkadii:
/kal - swieta biezacej domeny
/kal ishtar|imperium - inna domena
/kal status - stan synchronizacji
/kal stats [ishtar|imperium|all] - statystyki synchronizacji
/kal zegar on|off|status - zegar Mudleta
/kal zegar pozycja X Y - polozenie w pikselach
/kal zegar reset - automatyczne polozenie
/kal sync - wysyla komende czas na wyrazne zadanie
/kal system - pomiar Ciemnosci i ostatniej Apokalipsy
/kal system auto on|off|status - automatyczne pomiary co ok. 30 min (domyslnie OFF)
/kal on|off - pasywna synchronizacja
/bot calendar help`},
		{"config", `Konfiguracja:
/bot config server URL
/bot config token TOKEN
/bot debug on|off|status - diagnostyka w profilu Mudleta
/bot config status
/bot config test - sprawdz serwer i token
/bot config clear
/bot config help`},
		{"info", `Pomoc i wersja:
/bot help
/bot info help
/bot info version
/bot update help
/bot update check
/bot update now
/bot update status
/bot update on|off`},
		{"timer", `Timer - klucze i magia:
/bot timer help
/bot timer list [key|magic]
/bot timer archive
/bot timer keys
/bot timer check NAZWA
/bot timer add [key|magic] NAZWA [GILDIE] [DATA] | [LOKALIZACJA]
/bot timer show ID
/bot timer edit ID | DATA | GODZINY | GILDIE | LOKALIZACJA
/bot timer done ID - oznacz klucz jako Zrobiony i przenies do archiwum
/bot timer delete ID
ID egzemplarza znajdziesz na WWW lub Discordzie. Pola edycji oddzielaj znakiem |.`},
		{"map", `Radar:
/bot map help
/bot map on
/bot map off
/bot map status - stan i zapisany auto-start
/radar [on|off|status|help]`},
		{"lg", `Listy goncze:
/lg [filtr] - lista poszukiwanych, ? oznacza sugestie
/lg sprawdz lub /lg_sprawdz - przeczytaj list gonczy w tej lokacji
/lg lokacje | ostatni | kolor [kolor] | mithryl [kurs|reset] | test
/lg sync | on | off | status | help
/lg import - tylko admin, brakujace lokacje ze starej bazy
Wybor imienia i usuwanie listu na WWW /lg.`},
		{"bp", `Baza postaci:
/bp [fraza] - szukaj po imieniu, opisie, tytule lub gildii
/bp sync - pobierz i zastosuj pelna baze serwera
/bp import - tylko admin, wyslij brakujace imiona, opisy, tytuly i gildie
/bp on | off | status | help
Edycja na WWW /bp. Notatki, wrogowie i lokacje pozostaja lokalne.`},
		{"mob", `Mob Tracker:
/bot mob help
/bot mob on
/bot mob off
/bot mob status
/bot mob list [RODZAJ]
/bot mob sync
/bot mob map on|off|status
/bot mob delay [ms] - potwierdzenie GMCP po 0-5000 ms, domyslnie 500. 0 wylacza sprawdzanie.
/bot mob stats - statystyki sesji trackera
/bot mob reset - tylko lokalne wizyty
/bot mob import - import lokalnych wizyt
/mob [RODZAJ]
/mob delay [ms]
/mob on|off|status|list|sync|map|stats|reset|import|help`},
	}
	target = strings.ToLower(strings.TrimSpace(target))
	var out []string
	for _, s := range sections {
		if target != "" && target != s.module {
			continue
		}
		if s.module != "config" && s.module != "info" && !can(s.module) {
			continue
		}
		out = append(out, s.text)
	}
	return strings.Join(out, "\n\n"), len(out) > 0
}
