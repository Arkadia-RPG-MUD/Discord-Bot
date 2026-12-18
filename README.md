# Arkadia Bot — framework gildii v0.11.0

Samodzielny serwer Go 1.23+, Linux/Ubuntu. Jeden proces obsługuje WWW, Discord i Mudlet. Bez zależności Go spoza standardowej biblioteki i bez osobnej usługi bazy danych. Radar używa oryginalnej mapy DAT Delwinga i jego bibliotek przeglądarkowych. Bez Node.js, npm i konwersji na serwerze.

## v0.11.0 — Listy gończe i baza postaci

ArkadiaBot przechowuje jeden zestaw listów i jedną bazę postaci dla gildii. Zmiany na WWW są dostępne od razu dla kolejnych odczytów, także na Discordzie. Mudlet synchronizuje aktywne moduły po zalogowaniu i co 60 sekund. Możesz wymusić odświeżenie przez `/lg sync` lub `/bp sync`.

### Aktualizacja z v0.10.16

1. Zachowaj kopię katalogu danych serwera i pliku `Database_people.db` z profilu Mudleta. Zamknij Mudleta na czas kopiowania. Synchronizacja BP aktualizuje istniejące rekordy.
2. Jeśli masz patch, w katalogu źródeł v0.10.16 wykonaj poniższe polecenia. Przy korzystaniu z kompletnych źródeł v0.11.0 pomiń oba polecenia `git apply`.

   ```bash
   git apply --check arkadia-bot-v0.11.0.patch
   git apply arkadia-bot-v0.11.0.patch
   go test ./...
   make build
   ```

3. Wdróż nowy serwer w dotychczasowej usłudze. Po załadowaniu jej konfiguracji wykonaj `./arkadiabot register-discord` i zrestartuj usługę. Projektowy `scripts/deploy.sh` obsługuje rejestrację, jeśli wdrażasz zmiany z repozytorium i masz skonfigurowanego Discorda. Rejestrator aktualizuje `/bot`, `/lg` i `/bp`.
4. W **Administracja → Użytkownicy** zaznacz **Listy gończe** i **Baza postaci** dla odpowiednich kont. Administrator ma oba moduły domyślnie. Pozostałe konta zachowują dotychczasowe uprawnienia. Jeden token obsługuje wszystkie przydzielone moduły.
5. Wyłącz stary samodzielny skrypt `listy_goncze_v1` i jego aliasy. Pozostaw aktywne skrypty Arkadii i zachowaj ich pliki. Zaktualizuj pakiet ArkadiaBot w Mudlecie, a następnie użyj `/bot config test`. Paczkę możesz też zbudować przez `python3 scripts/build-mudlet-package.py`. Polecenie `/bot update now` pobiera wydanie dopiero po jego publikacji.
6. Przy pierwszym uruchomieniu na koncie administratora wybierz profil z aktualną bazą Arkadii. Po zakończeniu synchronizacji wykonaj **`/bp import`**. Po jego zakończeniu możesz wykonać **`/lg import`**, jeśli w profilu istnieje wcześniejszy plik `listy_goncze_db.lua`. Każdy import można ponowić. Pozostali użytkownicy pobiorą zmiany automatycznie.

Oba moduły są domyślnie włączone na serwerze. Opcje `LG_ENABLED=false` i `BP_ENABLED=false` wyłączają je niezależnie. Plik `REGISTRY_FILE` domyślnie nazywa się `registry.json` i powstaje obok `DATA_FILE`. Uwzględnij go w kopiach zapasowych. Podczas powrotu do v0.10.16 zachowaj ten plik. Sama zmiana wersji serwera nie cofa zmian w lokalnej bazie Mudleta.

### Listy gończe

| Polecenie w Mudlecie | Działanie |
| --- | --- |
| `/lg` lub `/lg elf` | Pokazuje wszystkie wpisy albo wyniki filtrowania. |
| `/lg sprawdz` lub `/lg_sprawdz` | Wysyła dokładnie `przeczytaj list gonczy` i odczytuje strony listu w aktualnej lokacji. |
| `/lg lokacje` i `/lg ostatni` | Wyświetla miejsca i czas skanów lub lokalny tekst ostatniego skanu. |
| `/lg kolor` i `/lg mithryl` | Ustawia kolor i opcjonalny przelicznik mithrylu dla porównań nagród. |
| `/lg test` | Uruchamia lokalny test parsera z 10 pozycjami. |
| `/lg import` | Administrator wczytuje stare listy z brakujących lokacji. Data skanu korzysta ze strefy `APP_TZ`. |
| `/lg sync`, `/lg on`, `/lg off`, `/lg status`, `/lg help` | Synchronizacja, auto-start, status i pomoc. |

Na WWW otwórz **Listy gończe → Przypisz imię**. Wybierz właściwą sugestię lub wpisz inne imię. Własny wpis ma pierwszeństwo. **Bez przypisania** z pustym polem imienia cofa wybór. Wszyscy z dostępem do LG mogą potwierdzać imiona. Administrator może przy tym zaznaczyć dodanie brakującej pary do BP oraz usunąć cały list z lokacji.

- Sugestie pochodzą z bazy serwera, dopisku na liście oraz imion znalezionych w lokalnej bazie dla danego opisu. Skan udostępnia te imiona, kwoty i miejsce listu. Surowe linie pozostają w profilu. Znak zapytania oznacza brak potwierdzenia, także gdy jest tylko jeden kandydat.
- Przypisanie dotyczy opisu w konkretnej lokacji. Po ponownym skanie pozostaje przy nadal obecnym opisie. Wpisy nieobecne w nowym skanie znikają z listu w tej lokacji. Inne lokacje zachowują swoje dane. Przy pustym skanie, wykrytej niepełnej pozycji, zmianie lokacji lub konflikcie ze świeższym skanem serwer zachowuje ostatni prawidłowy zapis. W razie konfliktu ponów skan.
- Kolorowane są opisy i potwierdzone imiona. Jawni wrogowie zachowują priorytet. LG nie dopisuje osób do listy wrogów ani nie tworzy skrótów bojowych. Parser rozpoznaje opisy złożone z trzech słów oraz nagrody w mithrylu, złocie, srebrze i miedzi.

### Baza postaci

| Polecenie w Mudlecie | Działanie |
| --- | --- |
| `/bp`, `/bp Mira`, `/bp WKS` | Wyszukuje po imieniu, opisie, tytule i gildii. Pokazuje do 25 wyników. |
| `/bp import` | Wysyła z profilu administratora tylko imiona, opisy, tytuły i gildie, w partiach po 200. Serwer przyjmuje wyłącznie brakujące pary. |
| `/bp sync` | Ponownie pobiera całą bazę i stosuje dane serwera w `scripts.people.db.people`. |
| `/bp on`, `/bp off`, `/bp status`, `/bp help` | Auto-start, stan i pomoc. |

Administrator edytuje postacie na WWW w **Bazie postaci**. ArkadiaBot jest źródłem aktualnych danych. Wspólne pola obejmują imię, opis, tytuł i gildię. Usunięcie tytułu lub gildii w formularzu czyści też lokalną wartość po synchronizacji. Notatki, oznaczenie wroga i ostatnia lokacja zostają w profilu. Nowe postacie otrzymują lokalnie nieznaną lokację. BP korzysta z numerów gildii z ArkadiaScripts. BK i PE mają wspólny kod 9, który przy imporcie jest zapisywany jako BK.

Para imię i opis rozróżnia imienników i postacie o podobnym wyglądzie. Przy zmianie imienia lub opisu bot zapamiętuje do 12 wcześniejszych par, aby odnaleźć właściwy wpis w Mudlecie. Nowy opis cofa potwierdzenia przy starym opisie. Archiwizacja wyłącza postać ze wspólnej listy i dalszych aktualizacji, pozostawiając kopie w profilach. Przywracanie jest dostępne w archiwum WWW. Samo logowanie nie wysyła lokalnej bazy do serwera.

Bez skryptów Arkadii można przeszukiwać pobraną bazę. Po ich wczytaniu lub wymianie bazy przez instalator klient ponawia synchronizację. W razie potrzeby wykonaj `/bp sync`. Krótkie polecenia mają też odpowiedniki `/bot lg ...` i `/bot bp ...`.

### Discord

Użyj `/lg`, `/lg szukaj:elf` albo `/bp szukaj:Mira`. Dostępne są także `/bot lg list` i `/bot bp search`. Wyniki zawierają po pięć pozycji, opcję `strona` i przyciski nawigacji. Odpowiedzi są prywatne dla wywołującego. Obowiązuje dotychczasowa kontrola serwera i ról Discorda. Te polecenia służą wyłącznie do odczytu.

### Testy

```bash
go test -race ./...
lua mudlet/arkadia_registry_test.lua
lua mudlet/arkadia_config_test.lua "$(mktemp -d)"
python3 scripts/test-release.py
```

Test modułów można dodatkowo uruchomić z katalogiem źródeł ArkadiaScripts jako pierwszym argumentem. Na serwerze testowym sprawdź z dwóch kont odczyt nowego listu, wybór imienia, zmianę tytułu i wynik `/przypomnij IMIE` w drugim profilu po synchronizacji.

## v0.10.16 — Potwierdzanie nowych lokacji mobów

Domyślnie po wykryciu moba Mudlet czeka **500 ms**. Do wspólnego katalogu zgłasza lokację dopiero wtedy, gdy po tym czasie otrzyma świeżą listę GMCP z tym samym numerem obiektu i nadal pasuje jego rodzaj. Każde wyjście z pokoju przerywa sprawdzanie, również gdy zaraz wrócisz. Mob, który bez przerwy podąża za postacią, nie tworzy kolejnych wpisów na trasie.

| Polecenie | Działanie |
| --- | --- |
| `/mob delay` | Pokazuje ustawione opóźnienie. |
| `/mob delay 750` | Ustawia 750 ms. Dozwolone są liczby całkowite od 0 do 5000. |
| `/mob delay 0` | Wyłącza dodatkowe potwierdzanie. Działa szybki zapis z v0.10.15. |
| `/mob delay 500` | Przywraca domyślny czas. |
| `/mob status` | Pokazuje stan trackera, mapy i opóźnienie. |
| `/mob stats` | Pokazuje wykrycia, potwierdzenia, pominięcia i liczbę zapytań GMCP od uruchomienia trackera. |

Działają również pełne polecenia `/bot mob delay` i `/bot mob stats`. Ustawienie `mob_delay_ms` pozostaje w profilu Mudleta. Zmiana wartości anuluje oczekujące sprawdzenia. Włącz `/bot debug on`, aby zobaczyć przyczyny pominięć. Po sprawdzeniu trasy użyj `/bot debug off`.

- **Nowe lokacje.** Czas biegnie od rozpoznania danego obiektu. Kolejne komunikaty o tym samym mobie nie zerują odliczania. Tracker korzysta z nowej listy `gmcp.objects.nums` odebranej po upływie ustawionego czasu. Jeśli jeszcze jej nie ma, prosi Arkadię o `objects.nums` i czeka na odpowiedź maksymalnie 1,5 s. Brak odpowiedzi oznacza pominięcie obserwacji. Pomiar czasu i sam odczyt pamięci Mudleta nie potwierdzają obecności moba.
- **Wydajność.** Wszystkie moby w pokoju współdzielą jeden timer weryfikacji. Tracker łączy zapytania i zachowuje odstęp co najmniej 250 ms między nimi. Bez oczekujących wykryć nie odpytuje gry. Synchronizacja katalogu działa jak wcześniej. Kilka potwierdzonych mobów jednego rodzaju w tym samym pokoju daje jeden wpis. Podświetlenie nowej lokacji pojawia się po zapisie na serwerze i pobraniu katalogu.
- **Znane lokacje.** Wizyta jest od razu widoczna lokalnie, także podczas szybkiego przejścia. Tracker wyszukuje ją po ID pokoju, a kolejne zapisy wizyt na dysku łączy w odstępach około sekundy. Przy wyłączeniu, rozłączeniu i zamknięciu profilu zapisuje oczekujące zmiany. Wizyty, numery obiektów GMCP i statystyki sesji pozostają lokalne.
- **Aktualizacja.** Po publikacji wydania użyj `/bot update now` lub poczekaj na automatyczną aktualizację przy ładowaniu profilu. Tracker współpracuje z serwerem v0.10.15. Aktualizacja serwera dodaje polecenia do pomocy. Wcześniejsze wpisy pozostają w katalogu.

Testy lokalne z symulacją zdarzeń Mudleta uruchomisz z katalogu projektu przez `lua mudlet/arkadia_mob_delay_test.lua` oraz `lua mudlet/arkadia_mob_test.lua`.

## v0.10.15 — Mob Tracker podczas szybkiego marszu

Mudlet zapamiętuje ID lokacji, czas i listę obiektów w chwili odebrania `gmcp.objects.nums`. Kolejny krok nie anuluje skanu poprzedniego pokoju. Raport do serwera i lokalna wizyta korzystają z tej samej obserwacji. Dane o wizytach pozostają w profilu Mudleta.

- Jeśli ten sam numer obiektu występuje bez przerwy w kolejnych pokojach, tracker przypisuje go do pierwszego z nich. Dotyczy to także moba idącego za graczem. Po zniknięciu numeru z pełnej listy obiekt można ponownie zarejestrować. Dwa różne moby tego samego rodzaju mogą zostać oznaczone obok siebie.
- Gdy opis dotrze po wyjściu z pokoju, tracker może jeszcze przez sekundę dopasować go do wcześniej zapamiętanego numeru obiektu. Nie opóźnia to zgłoszeń z kompletnym opisem. Przy sprzecznych ID z mappera pomija listę. Jeśli pierwsza lista pojawi się dopiero po zmianie lokacji, może zabraknąć informacji o tym, gdzie mob był widoczny.
- Po publikacji wydania zaktualizuj pakiet w Mudlecie przez `/bot update now` lub przy następnym załadowaniu profilu z włączoną automatyczną aktualizacją. Zmiana działa z serwerem v0.10.14. Wcześniejsze wpisy pozostają w katalogu. Błędne lokacje można usunąć pojedynczo w menu **Administracja → Zarządzanie mobami** (`/admin/mobs`).
- Aby sprawdzić trasę, włącz `/bot debug on`, przejdź przez kilka lokacji i wyłącz diagnostykę przez `/bot debug off`. W komunikatach `[DEBUG][MOB]` sprawdzisz ID lokacji wykrycia i pominięte powtórzenia. Testy lokalne uruchomisz przez `lua mudlet/arkadia_mob_test.lua`.

## v0.10.14 — Przypomnienia o świętach na Discordzie

Wejdź w **Administracja → Ustawienia kalendarza → Przypomnienia o świętach** (`/admin/calendar?tab=holidays`). Ustawienia są wspólne dla gildii. Po aktualizacji wszystkie przypomnienia o świętach oraz wzmianka `@here` są wyłączone.

1. Wybierz Ishtar lub Imperium albo wyszukaj święto. Dostępny jest cały kalendarz obu domen, również bez aktualnej synchronizacji.
2. W wierszu święta zaznacz 24 h, 6 h, 1 h, 30 min, 15 min lub **Start**. W polu **Inne (min)** możesz wpisać np. `5, 90`. Czasy są rzeczywiste. Jedno święto może mieć do 12 różnych terminów od 0 do 10 080 minut (7 dni) przed rozpoczęciem. Powtarzające się wartości są łączone.
3. Przykładowo zaznacz **1 h** i **Start** przy Saovine oraz **15 min** przy pełni Mannslieba. Każda kolejna pełnia w Imperium dostanie własne przypomnienie. Pełnie w Ishtarze mają osobny wiersz. **Wyczyść** wyłącza przypomnienia w danym wierszu.
4. Wybierz **Zapisz zmiany**. Zapis obejmuje obie domeny, także wiersze ukryte przez filtr. Zmiany terminów działają od najbliższego sprawdzenia, bez restartu usługi. Jeśli inny administrator zapisał zmiany w międzyczasie, odśwież formularz.

### Wysyłka

- Bot używa **kanału przypomnień o kluczach** z **Administracja → Discord** (początkowo `DISCORD_REMINDER_CHANNEL_ID`). Stałe wiadomości w kanale kalendarza działają niezależnie. Każdy, kto ma dostęp do kanału przypomnień, widzi wiadomości o świętach. Wzmianka `@here` wymaga odpowiednich uprawnień bota.
- Wysyłka wymaga włączonego Kalendarza, `REMINDER_ENABLED=true`, kanału przypomnień i tokenu bota. Dotychczasowe `REMINDER_HOURS` oraz `REMINDER_KINDS` dotyczą wyłącznie przedmiotów. Zmiana samego kanału Discorda wymaga restartu usługi. Wdrożenie tej wersji nie wymaga ponownej rejestracji komend ani zmian w profilu Mudleta.
- Serwer co 10 sekund przelicza terminy na podstawie zegara danej domeny i tabeli pór dnia. Działają LOCK, HOLDOVER i świeży czas przybliżony (oznaczony w wiadomości). Brak zegara, niepewna data, nieaktualny odczyt lub DESYNC wstrzymują przypomnienia tylko dla tej domeny.
- Obowiązuje cisza nocna z przypomnień o kluczach, domyślnie 23:00–06:00 w `APP_TZ`. Bot pomija terminy z tego okresu. Przy błędzie Discorda ponawia próbę w ciągu minuty od terminu. Nie nadrabia starszych alarmów ani zapowiedzi po rozpoczęciu wydarzenia. Także chwilowe zjawiska, np. pełnia Mannslieba, obsługują **Start**.
- Do kopii zapasowej włącz `<CALENDAR_FILE>.holidays.json` (ustawienia) i dotychczasowy `REMINDER_STATE_FILE` (potwierdzenia wysyłek). Dotychczasowe dane przypomnień działają bez ręcznej migracji. Bot rozróżnia termin, domenę, święto i dzień w grze, co ogranicza duplikaty po restarcie i po korekcie zegara.

## v0.10.13 — Publiczne zegary i prognoza Apokalipsy

Po włączeniu Kalendarza wspólny nagłówek WWW pojawia się nad menu i na ekranie logowania. Pokazuje czas Ishtaru i Imperium, ostatnią Apokalipsę, wiek świata, postęp Ciemności i orientacyjny termin kolejnej Apokalipsy. Znak ≈ oznacza czas przybliżony. Terminy rzeczywiste na WWW są wyświetlane w strefie `APP_TZ`, domyślnie Europe/Warsaw.

- **Administracja → Ustawienia kalendarza → Ciemność po odrodzeniu świata** (`/admin/calendar`). Wpisz wartość początkową, np. 4,5 lub 6, i wybierz **Zapisz**. Domyślnie jest to **5%**. Ustawienie dotyczy obu domen. Serwer zapisuje je w `<CALENDAR_FILE>.world.json` także przed pierwszym odczytem. Zachowuje je po restarcie i po kolejnych Apokalipsach. Dane v0.10.12 działają bez migracji.
- **Pierwszy odczyt.** Przy dodatnim wzroście tempo w punktach procentowych na dobę wynosi `(odczyt % − wartość początkowa %) / czas od odrodzenia do odczytu w dobach`. Termin progu to chwila odczytu powiększona o `(próg − odczyt) / tempo` dób. Wstępny szacunek nie tworzy sztucznych pomiarów. Po zebraniu pomiarów obejmujących co najmniej 6 godzin w ostatnich 72 godzinach serwer przechodzi na regresję z rzeczywistych danych. Zmiana wartości początkowej nie zmienia tego trendu ani historii. Nadal obowiązuje limit świeżości pomiaru wynoszący 6 godzin.
- **Przykład.** Świat odrodził się 10.12.2026 o 09:11:14. Dnia 17.12.2026 o 13:49:46 Ciemność opanowała 56% świata. Przy 5% po odrodzeniu wstępne tempo wynosi 7,09 pkt proc. na dobę. Próg 94% wypada około 22 grudnia o 22:28, a 95% około 23 grudnia o 01:51. Termin 100% jest teoretyczny. Typowe 14–15 dni od odrodzenia pozostaje osobnym punktem odniesienia.
- **Wiek świata** jest różnicą między bieżącym czasem serwera a datą odrodzenia. Pole `Swiat istnieje` w odpowiedzi na `system` służy wyłącznie do kontroli spójności i rozstrzygania niejednoznacznych godzin przy zmianie czasu. WWW odlicza sekundy lokalnie, odświeża publiczny nagłówek co 30 sekund i po powrocie do karty. Po rozłączeniu wszystkich klientów zegar nadal działa. Wykrycie nowej Apokalipsy wymaga kolejnej odpowiedzi na `system`.
- **Prywatność.** Publiczne są tylko dane nagłówka (`GET /ui/world.json`). Szczegółowy Kalendarz, lista świąt, historia, diagnostyka i ustawienia wymagają dotychczasowych uprawnień. Gdy `CALENDAR_ENABLED=false`, nagłówek i publiczne dane są wyłączone.
- **Discord.** Na kanale kalendarza wiadomość „Zegar Arkadii” grupuje terminy jasności i ciemności. Osobna karta pokazuje postęp Ciemności, wiek świata z dokładnością do minuty i prognozy. W „Kalendarzu świąt” wyróżnione są wydarzenia trwające i najbliższe. Obie wiadomości aktualizują się na miejscu.
- **Aktualizacja.** Uruchom nowy backend z dotychczasową konfiguracją. Po publikacji paczki Mudleta użyj `/bot update now` lub uruchom profil z włączonymi aktualizacjami. Wpisz `system` lub `/kal system`. Opcjonalne automatyczne pomiary włączysz przez `/kal system auto on`. Rejestracja poleceń Discorda pozostaje bez zmian.

## v0.10.12 — Kalendarz · Ciemność i Apokalipsa

W Kalendarzu na WWW oraz w wiadomości **Zegar Arkadii** na kanale kalendarza Discorda widać ostatni restart, wiek świata, odsetek zajętej pamięci LPMud i czas ostatniego pomiaru. Tę samą kartę zwraca `/bot calendar clock`. Ciemność jest wspólna dla Ishtar i Imperium. Działa również bez LOCK i poza zasięgiem mappera. Pomiar nie zmienia zegarów gry.

1. Zaktualizuj backend i zachowaj dotychczasowe dane. Używany jest dotychczasowy kanał kalendarza. Nie trzeba rejestrować nowych komend Discorda.
2. Po publikacji wydania Mudleta użyj `/bot update now` lub uruchom profil z włączonymi aktualizacjami. Konto musi mieć dostęp do Kalendarza, a moduł ma być włączony przez `/kal on`.
3. Wpisz w grze `system` albo użyj `/kal system`. Sprawdź datę restartu i procent Ciemności na WWW oraz Discordzie. Sam przycisk **Synchronizuj** na WWW odświeża dane serwera.
4. Aby zbierać serię bez ręcznego wpisywania polecenia, włącz `/kal system auto on`. Stan sprawdzisz przez `/kal system auto status`, a automatyczne polecenia wyłączysz przez `/kal system auto off`. Ustawienie jest zapisywane w profilu i domyślnie wyłączone. Wyłączenie automatu nadal pozwala odczytywać odpowiedzi na ręczne `system`.

**Zbieranie danych.** Przy odświeżaniu kalendarza połączony profil z rozpoznaną postacią i włączonym automatem sprawdza, czy od ostatniego pomiaru minęło 30 minut. Serwer przydziela zadanie jednemu profilowi na minutę. Przy braku odpowiedzi inny profil może spróbować ponownie. Bez zalogowanych graczy pomiary się zatrzymują. Mudlet przesyła cztery wartości z odpowiedzi na `system`. Serwer odczytuje daty według Europe/Warsaw, sprawdza je z czasem istnienia świata i odrzuca spóźnione lub niespójne dane.

**Prognoza.** Tempo w punktach procentowych na dobę rzeczywistą wyznacza regresja liniowa z maksymalnie 72 godzin bieżącego cyklu. Potrzebne są co najmniej dwa pomiary oddalone o co najmniej 6 godzin. W każdym kwadransie zostaje ostatni odczyt. Przy dodatnim trendzie i wzroście od początku badanego okresu termin liczymy od ostatniego pomiaru, dodając różnicę do progu podzieloną przez tempo. Prognozę wstrzymujemy po 6 godzinach bez pomiaru. Przekroczony termin wymaga potwierdzenia, a wynik wykraczający poza 60 dni pokazujemy jako „Ponad 60 dni”.

**Interpretacja.** Progi 94% i 95% wyznaczają orientacyjny przedział Apokalipsy. Termin 100% zakłada dalszy wzrost bez restartu. Dodatkowo zawsze podajemy daty 14 i 15 dób od odrodzenia. To osobny punkt odniesienia, dostępny już po pierwszym odczycie. Serwer nie zakłada zerowego zużycia pamięci po starcie.

**Historia.** Na WWW rozwiń „Pomiary i poprzednie cykle”. Wykres przedstawia bieżący cykl. Późniejsza data odrodzenia rozpoczyna nową serię. Zachowujemy podsumowania 24 wcześniejszych cykli z datami restartów, ostatnim pomiarem, zaobserwowanym maksimum i tempem. Brak danych pomiędzy restartami może oznaczać pominięty cykl. W kopiach zapasowych uwzględnij plik `<CALENDAR_FILE>.world.json` (domyślnie `data/calendar.json.world.json`). Plik powstaje przy pierwszym pomiarze.

## v0.10.11 — Discord · klucze i magia

Przy `DISCORD_BOARD_ENABLED=true` „Rejestr gildii” wraca na koniec rozmowy. Co około 5 sekund bot sprawdza ID ostatniej wiadomości osobno na każdym kanale. Po serii wpisów publikuje jedną aktualną tabelę z wyciszonymi powiadomieniami push i zapisuje jej ID, po czym usuwa poprzednią tabelę. Wiadomości graczy i karty dodanych przedmiotów zostają. Jeśli rejestr jest już ostatni, bot edytuje go w miejscu tylko po zmianie danych lub przy odświeżeniu godzinowym.

- Każde nowe dodanie z Discorda, WWW lub Mudleta trafia na kanał kluczy albo magii zgodnie z typem przedmiotu. Jeden skonfigurowany kanał obsługuje oba typy. Karty są widoczne dla wszystkich osób z dostępem do kanału. Bot nie używa do nich `@everyone` ani `@here`. Dostarczanie powiadomień zależy od ustawień odbiorców.
- Na właściwym kanale odpowiedź na `/bot timer add` jest od razu publiczną kartą. Na innym kanale tylko autor dostaje potwierdzenie z odsyłaczem do właściwego kanału. Po użyciu **Dodaj** bot zamyka prywatne wyniki wyszukiwania i publikuje kartę osobno. Wyszukiwanie, błędy oraz odpowiedź na `/bot timer show` pozostają prywatne. Przyciski modyfikujące dane nadal wymagają dozwolonej roli.
- Zachowaj `DATA_FILE` oraz pliki stanu rejestrów. Nie trzeba migrować danych ani ponownie rejestrować komend po aktualizacji z v0.10.10. Uruchom nowy backend z dotychczasową konfiguracją. Stare rekordy nie generują kart. Wysyłka oczekujących kart przez REST jest wznawiana dla aktywnych wpisów po restarcie i tylko na pierwotnym kanale. Po błędzie Discorda bot ponawia synchronizację po około minucie.
- Sprawdź **View Channel**, **Read Message History**, **Send Messages** i **Embed Links** na obu kanałach. Pusta historia może oznaczać brak uprawnień, dlatego bot najpierw sprawdzi istniejący rejestr. Do przesuwania tabeli nie jest potrzebna rola administratora, Manage Messages, Gateway ani Message Content Intent.
- Po przeniesieniu zmienia się ID tabeli. Dawne linki i ręczne przypięcia tej wiadomości tracą ważność. `/bot timer list` zwraca aktualne odsyłacze. Zegar i kalendarz pozostają na swoich miejscach.

**Test po wdrożeniu.** Wyślij dwie wiadomości na kanale kluczy i sprawdź po kilku sekundach, czy pod nimi jest jeden rejestr. Dodaj klucz z tego kanału, a magię przez formularz lub z innego kanału. Drugim kontem sprawdź publiczne karty na odpowiednich kanałach oraz brak dodatkowej karty po odświeżeniu i restarcie.

## v0.10.10 — daty świąteczne i stabilność LOCK

- Ishtar: nazwa święta nie jest datą. Noc przed północą przypada na ostatni dzień poprzedniej pory, po północy oraz dzień świąteczny na pierwszy dzień kolejnej pory (Saovine: 45 Velen / 1 Saovine). Wszystkie osiem świąt korzysta z tej samej reguły. Nietypowa godzina nocy i niepotwierdzone daty świąteczne Imperium są traktowane ostrożnie.
- Przy niejednoznacznej dacie zgodna godzina nie zmienia kotwicy ani LOCK; rozbieżna godzina unieważnia LOCK, ale data pozostaje orientacyjna, aż do jednoznacznej odpowiedzi `czas`. Bez kotwicy taki pomiar nie tworzy daty. GMCP nie uczy tabeli jasności z niepotwierdzonej daty.
- `/kal stats` i WWW pokazują osobne liczniki różnic dat i godzin, niejednoznacznych świąt i czas ciągłej synchronizacji (łącznie z HOLDOVER). Statystyki korekt obejmują teraz także rekalibrację przez `czas`; wcześniej rejestrowały tylko korekty GMCP. Nowe liczniki zaczynają się od zera, a stara kotwica zachowuje ostatni znany moment LOCK.
- Wdrożenie nie resetuje danych. Jeżeli wcześniejszy błąd przesunął datę, po aktualizacji backendu wykonaj ręcznie `czas` (lub kliknij zegarek), aby potwierdzić poprawną datę; w razie korekty następne przejście GMCP odtworzy LOCK. Zapisane wcześniej próbki tabeli jasności pozostają bez zmian — błędnych historycznych obserwacji nie da się wiarygodnie odtworzyć z agregatów.

## v0.10.9 — Zrobiony

Aktywny egzemplarz klucza można oznaczyć jako **Zrobiony**. Znika z aktywnego rejestru i z kolejnych przypomnień. Zachowuje oryginalną datę wygaśnięcia, a termin usunięcia z archiwum liczy się od chwili oznaczenia według `ARCHIVE_DAYS` (domyślnie 7 dni). Opcja nie zmienia katalogu, pozostałych egzemplarzy ani magii. Zwykłe usunięcie i wygaśnięcie działają jak wcześniej.

- WWW — wybierz **Zrobiony** obok klucza i potwierdź.
- Discord — na liście wybierz „Oznacz klucz jako zrobiony…” i potwierdź w prywatnej wiadomości. Na karcie klucza przycisk **Zrobiony** działa od razu. Dostępne są też `/bot timer done id:…` i `/bot timer archive`.
- Mudlet — na liście lub karcie klucza kliknij `[Zrobiony]`, potem `[Potwierdz]`. Polecenie `/bot timer done ID` działa bez dodatkowego pytania. Archiwum otwiera `/bot timer archive`.
- API modułu timer — komenda `done` przyjmuje `id` oraz opcjonalne `version`. W archiwum zwraca `status: "done"`, `archived: true`, `done: true` i `removed_at`. Dotychczasowe pliki danych nie wymagają migracji.
- Najpierw zaktualizuj serwer. Jeśli nie używasz `scripts/deploy.sh`, po wdrożeniu zarejestruj komendy przez `arkadiabot register-discord`. W Mudlecie zainstaluj aktualizację po opublikowaniu wydania.

## v0.10.8 — Discord · Zegar Arkadii i Kalendarz świąt

W tym samym kanale Discorda bot utrzymuje dwie wiadomości. Dotychczasowy identyfikator pozostaje przy kalendarzu. Zegar przy pierwszym uruchomieniu dostaje osobny identyfikator. Zachowaj oba pliki stanu, `<CALENDAR_BOARD_STATE>.<kanał>.json` oraz `<CALENDAR_BOARD_STATE>.clock.<kanał>.json`. Bot potrzebuje uprawnień do wyświetlania kanału, wysyłania wiadomości i osadzania linków (Embed Links). Zegar odświeża się co około 5 sekund. Kalendarz aktualizuje się po zmianie wydarzeń oraz przy kontrolnym odświeżeniu co godzinę.

- `/bot calendar clock [domain]` pokazuje godzinę IG, datę, porę roku, jasność, momenty jej zmian i stan synchronizacji. Kolory wskazują wschód, dzień, zmierzch i noc. Czerwień sygnalizuje problem z synchronizacją.
- `/bot calendar list [domain]` pokazuje święta i fazy księżyca. Zielony znacznik oznacza trwające wydarzenie. W widoku obu domen limit wynosi po 6 pozycji, a po wyborze jednej domeny do 8. Discord wyświetla terminy rzeczywiste w strefie odbiorcy.
- Obie komendy odpowiadają prywatnie. Argument `domain` przyjmuje `ishtar`, `imperium` lub `all`. Po zmianie wersji zarejestruj komendy przez `arkadiabot register-discord` w środowisku usługi. Przy wdrożeniu przez `scripts/deploy.sh` z konfiguracją Discorda ten krok jest automatyczny.

## v0.10.7 — wspólna diagnostyka Mudleta

- `/bot debug on` włącza, `/bot debug off` wyłącza, a `/bot debug` i `/bot debug status` pokazują stan. Domyślnie OFF. Opcja jest zapisana w profilu Mudleta, działa bez tokenu i nie restartuje modułów.
- OFF zachowuje wyniki ręcznych poleceń, instrukcje konfiguracji, błędy, ostrzeżenia, zmiany wersji, komunikat o udostępnianiu pozycji, potwierdzenie pierwszej synchronizacji MOB i dodania nowych mobów. Rutynowe potwierdzenia GMCP, kontrola dostępu i brak nowej wersji przy starcie są ciche.
- ON dodaje w konsoli wiersze `[DEBUG][moduł]`. Pokazuje uprawnienia, stan domen i źródło jasności, synchronizacje GMCP, cykliczne odświeżenia katalogu, wysyłkę pozycji i etapy aktualizacji. Dla wspólnego API podaje numer żądania, operację, wynik i czas oczekiwania. Nie wypisuje parametrów żądań, nagłówków ani pełnych odpowiedzi.
- Oba tryby mają identyczne harmonogramy i uprawnienia. Diagnostyka nie tworzy własnego pliku logu. Jeśli w Mudlecie włączono logowanie konsoli, komunikaty mogą trafić do jej historii.

## v0.10.6 — zegar po zalogowaniu do Mudleta

Po wczytaniu profilu lub ponownym połączeniu pierwszy odczyt GMCP pomieszczenia, czasu lub obiektów wystarcza do sprawdzenia uprawnień i pobrania kalendarza. Nie trzeba czekać na identyfikator lokacji w mapperze. Jeśli domena jest nieznana, pojedynczy dostępny zegar serwera ma znak zapytania (np. ISHTAR?). Gdy dostępne są oba, pasek pokazuje dwie godziny. Taki podgląd nie kieruje lokalnych obserwacji do żadnej domeny. Domenę ustala GMCP lub odpowiedź gry na `czas`.

Kliknięcie paska wysyła jednokrotnie `czas` tak jak `/kal sync`, także gdy brak synchronizacji. Listę świąt wyświetla `/kal`. Wschód ma tło bursztynowe, dzień niebieskie, zmierzch fioletowe, noc granatowe. Bez rozpoznanej fazy obowiązuje kolor lokalnego dnia lub nocy, a przy braku danych szary.

## v0.10.5 — jasność, pory roku i HOLDOVER

- Administracja → Ustawienia kalendarza → Pory dnia (`/admin/calendar`) zawiera oddzielne tabele dla 360 dni Ishtaru i 400 dni Imperium. W wierszu daty wybierz godzinę „Jasno od” i „Ciemno od” w czasie gry. Zapis dotyczy jednego wiersza. Opcja Auto przywraca wyliczenie dla wybranego przejścia.
- Wschód zaczyna się godzinę IG przed rozjaśnieniem, zmierzch godzinę IG przed zapadnięciem ciemności. Przejściowo przyjmujemy godziny z dawnej tabeli za początek wschodu i zmierzchu, a zmianę jasności godzinę później. Pora roku wynika z daty domeny.
- Pomiar tworzy zaakceptowana zmiana flagi GMCP z ustaloną datą i godziną. Początkowa migawka i duplikaty nie dodają pomiarów. Jeżeli `czas` zakwestionuje kotwicę przed upływem godziny IG, serwer wycofa jej próbkę. Każde przejście ma osobny histogram. Auto wybiera najczęstszą godzinę, przy remisie preferuje ostatni pomiar, a bez danych korzysta z wartości sezonowej. Ręczna godzina zachowuje pierwszeństwo w prognozie. Obserwacje są nadal zbierane. Plik `<ścieżka kalendarza>.solar.json` należy uwzględnić w kopii zapasowej.
- WWW i Discord oznaczają jasność jako prognozę po 180 s bez odczytu GMCP, o ile znana jest data i godzina. Mudlet w bieżącej domenie korzysta w pierwszej kolejności z lokalnego GMCP. Zegarek podaje sezon, fazę, jasność i odliczanie do najbliższej przewidywanej zmiany jasności. Szczegóły w `/kal`.
- Po 6 godzinach RL od ostatniego przejścia GMCP stan LOCK zmienia się na HOLDOVER. Serwer kontynuuje obliczenia bez limitu czasu, również po restarcie z zachowaną kotwicą. Zgodne `czas` zachowuje minuty. Rozbieżność ustawia DESYNC i przywraca godzinę z gry. Następne zaakceptowane przejście GMCP przywraca LOCK. Sam upływ czasu nie dostarcza nowych pomiarów.
- Aktualizuj backend i pakiet Mudleta razem. Testy backendu uruchom poleceniem `go test ./...` z Go 1.23 lub nowszym.

## v0.10.4 — DZIEŃ i NOC wyłącznie z GMCP

Pasek i /kal odczytują gmcp.room.time.daylight także przy braku map.domain, daty i LOCK. Jeśli domena jest nieznana, /kal pokazuje lokalną porę raz przed listą domen. Odczyt bez domeny nie jest wysyłany jako obserwacja Ishtar ani Imperium. Pierwsze przypisanie domeny inicjuje stan bez wymuszania LOCK.

WWW i Discord pokazują odczyt GMCP z danej domeny przez 180 sekund od obserwacji. Gdy brakuje aktualnej flagi, pokazują brak danych. Tabela sezonowa służy wyłącznie do prognozowania terminów i diagnostyki. API udostępnia bieżącą porę w polu daylight na poziomie domeny. Usunięto wyliczane pole solar.daylight.

## v0.10.3 — autorytatywna godzina z czas, GMCP i odzyskiwanie LOCK

- Poprawka po rzeczywistym logu 30 Velen: przejście GMCP otrzymało 18:00 według tabeli, gra potwierdziła 19:00. Tabela wschodu/zmierzchu nie zmienia już kotwicy; różnica z tabelą jest wyłącznie diagnostyczna. Przy przybliżonym zegarze przejście jest przypisywane do kolejnej pełnej godziny (tak jak w publicznym [pasku czasu](https://packages.mudlet.org/packages/pasek-kalendarz-arkadia)); przy LOCK stosujemy najbliższą pełną godzinę, żeby opóźnienie pojedynczego eventu nie powodowało skoku o godzinę.
- `czas`: data i pełna godzina mają bezwzględny priorytet. Zgodna pełna godzina zachowuje minuty; niezgodność natychmiast ustawia zgłoszoną godzinę z minutą 00, resetuje LOCK, usuwa oczekujące przejście i czeka na kolejne rzeczywiste GMCP. Minuty przybliżone: błąd maksymalnie 1h IG (120 s RL) po rekalibracji. Nie potrzebujemy drugiego konta. Stare/duplikowane obserwacje przejścia sprzed resetu nie mogą natychmiast przywrócić LOCK. Autoryzowany użytkownik modułu może więc zmienić wspólną godzinę; tokeny należy przydzielać zaufanym graczom.
- NOC/DZIEŃ: Mudlet korzysta z `gmcp.room.time.daylight`, także bez kotwicy. Początkowa migawka i kolejne migawki (co najwyżej raz na minutę RL, podczas odbioru GMCP) są przekazywane na backend oddzielnie od pomiarów przejścia. Nie ustanawiają LOCK. WWW/Discord wykorzystują świeżą flagę do 180 s RL, potem oznaczają stan jako prognozę. Prognozy terminów wschodu/zmierzchu pozostają tabelaryczne.
- Mudlet zachowuje ostatnią znaną domenę, gdy GMCP nie zawiera map.domain, np. w podziemiu. Przy rzeczywistej zmianie domeny pierwszy odczyt to nowa migawka, a nie przejście. Powtórzone identyczne linie `czas` w ciągu sekundy są pomijane. `/kal` bez znanej domeny pokazuje obie.
- Statystyki obejmują rekalibracje po rozbieżności; zachowane dane poprzednich wersji. Migawki stanu dnia/nocy nie zwiększają liczby pomiarów zegara. Stare kotwice pozostają czytelne. Po wdrożeniu backendu i Mudleta wykonaj `/kal sync` (lub `czas`) przy niezgodności. Następny rzeczywisty event GMCP ponownie ustanowi LOCK. Klient nie wysyła automatycznie żadnych komend do gry.

## v0.10.2 — LOCK, statystyki, wschód i zmierzch oraz zegar Mudleta

- LOCK oznacza świeżą kotwicę z rzeczywistej zmiany flagi GMCP (nie tylko wąski przedział z komendy `czas`). Przy LOCK interfejs nie pokazuje ±; przybliżony przedział jest pokazany tylko wtedy, gdy jest dostępny. Nie oznacza to matematycznej gwarancji zerowego opóźnienia sieci. Stara kotwica bez potwierdzonego GMCP pozostaje przybliżona do następnego pomiaru przejścia.
- Statystyki osobno na domenę w `CALENDAR_FILE.stats.json` (np. calendar.json.stats.json): liczba obserwacji daty/GMCP, przyjęte, duplikaty, oczekujące, odrzucone, konflikty, liczba nowych LOCK wschodu/zmierzchu oraz ostatnia, średnia bezwzględna i maksymalna bezwzględna korekta w sekundach RL. Zbieranie zaczyna się po aktualizacji; reset kotwicy nie kasuje statystyk. Dane zbiorcze bez identyfikatorów graczy. WWW: rozwijane Statystyki synchronizacji; Mudlet: `/kal stats`, `/kal stats all`.
- Najbliższe wschody i zmierzchy z godziną IG, czasem RL i odliczaniem według sezonów, z obsługą kolejnego dnia i roku. WWW odlicza sekundy lokalnie; Discord używa znaczników czasu; Mudlet `/kal` pokazuje oba terminy, a zegar najbliższy. Są to prognozy na podstawie tabel sezonowych; odczyt GMCP nadal koryguje właściwy zegar, także w razie różnicy wobec tabeli.
- Zegar Mudleta (domyślnie ON tylko przy działającym, dozwolonym module) prezentuje domenę, dzień/noc, godzinę, datę, dzień roku, stan LOCK i odliczanie. Działa od kotwicy serwera, interpoluje lokalnie; HTTP do własnego serwera co 30 s przy widocznym zegarze, co 5 min bez niego. Nie wysyła automatycznie komendy do gry. Od v0.10.6 kliknięcie zegara wysyła `czas`. `/kal zegar on|off|status`, `/kal zegar pozycja X Y` (piksele), `/kal zegar reset` (domyślnie prawy górny róg). Preferencje w profilu Mudleta. Stary pasek czasu można wyłączyć/odinstalować po sprawdzeniu nowego.
- Aktualizuj zarówno backend, jak i Mudlet. Po wdrożeniu w razie potrzeby wykonaj `/kal sync` i poczekaj na najbliższe przejście GMCP. Kompilację i publikację paczki wykonuje dotychczasowe CI.

## v0.10.1 — GMCP i zegar WWW na żywo

- Mudlet nasłuchuje `gmcp.room.time`, `gmcp.room.info` i `gmcp.objects.data`, tak jak [pasek czasu](https://github.com/Isithunzi000/arkadia-mudlet-pasek_czas). Flaga dnia/nocy jest zapamiętywana niezależnie od lokacji; pierwsze odczyty i zmiany domeny są tylko stanem bazowym. Identyczne migawki nie powodują ponownej synchronizacji. Każde przejście wypisuje komunikat GMCP i odpowiedź backendu.
- Wschód/zachód ustawia pełną godzinę na znaczniku czasu obserwacji, a nie odbioru HTTP. Mudlet koryguje własny znacznik czasu na podstawie próbki zegara serwera (RTT do 3 s). Gdy kotwica jest przybliżona, tabela sezonowa pomaga rozstrzygnąć godzinę; po LOCK nie zastępuje rzeczywistego pomiaru. Rozbieżność tabeli jest diagnostyczna. GMCP sprzed pierwszej daty można połączyć z `czas` w ciągu 120 s RL. Zgodne `czas` potwierdza datę, nie przesuwa dokładnej kotwicy. Kolejne GMCP przedłużają LOCK; po 6 h bez obserwacji status jest nieaktualny. Po 24 h bez sprawdzenia zegara nowa data może ustalić nową kotwicę. Duplikaty wschodu/zachodu od różnych graczy nie przesuwają zegara.
- WWW: po wejściu na /calendar pobierana jest faza roku, czas serwera (ms), długość roku i okresy. JavaScript odmierza czas lokalnie zegarem monotonicznym co 250 ms, uwzględnia przełomy dnia/roku i odliczanie wydarzeń. 1 minuta IG = 2 sekundy RL. Sync HTTP co 10 s, przy powrocie do karty i po kliknięciu Synchronizuj; awaria HTTP nie zatrzymuje lokalnego zegara. Widać ostatni GMCP i źródło kotwicy. Nie jest potrzebny npm ani żadna dodatkowa paczka.
- Precyzja ±2 s RL po GMCP to szacunek modelu przy sprawnych zegarach/połączeniach, nie gwarancja bezwzględnej dokładności gry. Stare kotwice JSON pozostają czytelne; najlepiej po aktualizacji wykonać `/kal sync`, następny wschód/zachód zaktualizuje je do nowego modelu.
- Testy: `node internal/calendar/calendar_test.cjs`, `texlua mudlet/arkadia_calendar_test.lua`, `go test ./internal/calendar ./internal/accounts`.

## v0.10.0 — Kalendarz Arkadii (historia wydania)

- Nowy moduł `calendar`, oddzielne uprawnienie w Administracja → Użytkownicy. Admin ma dostęp automatycznie, istniejące konta bez nowego uprawnienia nie widzą modułu. WWW: `/calendar` i chronione `/calendar/status` (odświeżanie co 10 s). Admin może zresetować kotwicę wybranej domeny, z kontrolą CSRF. `CALENDAR_ENABLED=false` wyłącza moduł.
- Wspólny backend wylicza terminy RL (strefa APP_TZ), bieżącą datę i godzinę IG, aktywne i najbliższe wydarzenia. Dwie niezależne kotwice zapisane atomowo w `CALENDAR_FILE` (domyślnie calendar.json obok DATA_FILE). Przelicznik 2 s RL/minutę IG; Ishtar 360 dni, Imperium 400 dni według aktualnych skryptów (Wiki podaje odmienną długość Imperium).
- `/kal` pobiera z serwera kalendarz aktualnej domeny z GMCP, `/kal ishtar|imperium|all` wybiera ręcznie; `/kal status` pokazuje stan; `/kal sync` wysyła jednorazową komendę `czas` na wyraźne żądanie użytkownika, `/kal on|off` zapamiętuje preferencję pasywnej synchronizacji (domyślnie ON). `/bot calendar help`. Niepotrzebne inne paczki. Po starcie i zmianie domeny klient pobiera prognozę, następnie co 5 minut (HTTP do naszego serwera). Nasłuchuje odpowiedzi na `czas` i zmian GMCP day/night, tylko w tej samej lokacji i domenie. Nigdy nie pyta gry automatycznie; nie wysyła współdzielonych, ekstrapolowanych danych jako niezależnych pomiarów.
- Pierwsze `czas` wyznacza przybliżoną godzinę. Serwer przyjmuje wyłącznie świeże obserwacje z autoryzowanego API (token, moduł calendar); sam parsuje linię daty, uwzględnia niepewność, zawijanie roku i dodatkowe obserwacje. Zgodne przedziały zawęża; LOCK oznacza niepewność do ±10 sekund RL, nie gwarancję dokładności gry. Sprzeczna data zachowuje dotychczasową kotwicę, rekalibracja wymaga dwóch różnych kont w ciągu 10 minut lub resetu przez admina. Po 6 h bez obserwacji albo 24 h bez jednoznacznej daty prognoza jest oznaczona jako nieaktualna. Brak kotwicy = brak terminów, bez zgadywania. Backend nie loguje się autonomicznie do gry (pkt 2 zasad Arkadii); synchronizuje się przez autoryzowane pomiary graczy. Po wdrożeniu wpisz `czas` przynajmniej raz w każdej domenie, najlepiej w pobliżu przejścia dnia/nocy.
- Discord: w `/admin/discord` wpisz ID osobnego kanału #kalendarz i zrestartuj usługę. Opcjonalny env DISCORD_CALENDAR_CHANNEL_ID (wartość początkowa). Oddzielna aktualizowana wiadomość (nie spam nowych postów; względne czasy Discorda); stan osobno od rejestru kluczy/magii. Po wdrożeniu uruchom `arkadiabot register-discord` z dotychczasowym środowiskiem, aby dodać `/bot calendar list [domain]`. Uprawnienia z ról jak w innych komendach Discorda; widoczność stałej wiadomości wynika z uprawnień kanału.
- Wydarzenia: święta Ishtar od zachodu (24h IG), pełnia, festyn w Eysenlaan; święta Imperium, Hexennacht, nowie, pełnie, dni sezonowe, dodatkowe stałe święta Wiki i prognoza Geheimnisnacht (okno w Europe/Warsaw na podstawie obserwacji społeczności, nie oficjalna gwarancja). Kolejne 8 wydarzeń na WWW i w Mudlecie, 6 na domenę w stałej wiadomości Discorda.
- Dane kalendarzowe i interpretację odpowiedzi czasu zweryfikowano z opisami i publicznymi źródłami: [pasek czasu](https://github.com/Isithunzi000/arkadia-mudlet-pasek_czas), [Imperium](https://github.com/Isithunzi000/arkadia-mudlet-calendar_imperium), [Ishtar](https://github.com/Isithunzi000/arkadia-mudlet-calendar_ishtar), [ArkadiaWiki](https://wikipedia.arkadia.rpg.pl/view/Kalendarz). Implementacja zegara, konsensusu, API, UI i tabel jest własna. Daty wydarzeń są prognozami z tych reguł; należy sprawdzić w rzeczywistej grze.
- Pakiet budowany z sześciu źródeł Lua przez istniejący workflow release repozytorium dystrybucyjnego. Bez mpackage w Git.

## v0.9.8 — diagnostyka Mudleta i konfiguracja konta

- Po instalacji lub wczytaniu profilu bez konfiguracji paczka wskazuje nastepny krok: `/bot config server https://ADRES_SERWERA.com`, pobranie osobistego tokenu w WWW → Moje konto i `/bot config token TOKEN`.
- Po ustawieniu tokenu wykonywany jest test serwera i konta niezaleznie od polaczenia z gra. `/bot config test` ponawia test recznie; `/bot config status` wyswietla adres, stan tokenu (bez jego tresci) i ostatni wynik. Poprawna odpowiedz zawiera wersje backendu, login i tylko przydzielone moduly. Autostart modulu nadal wymaga gotowej lokacji w grze.
- Literowki nie sa wysylane na serwer. `/bot updat` wskazuje `/bot update`. Brak dostepu, odrzucony token, nieznany endpoint, DNS, TLS, timeout, proxy 502/504 i przerwy serwisu maja osobne komunikaty oraz bezpiecznie skrocony szczegol transportu.
- Mudlet wysyla naglowek `X-Arkadia-Errors: json-v1`, aby czytelna tresc bledu walidacji/konfliktu (400/409) po autoryzacji mogla dotrzec w JSON (`error`, `code`, `http_status`) przez zdarzenie HTTP Done. Nie oznacza to wykonania operacji. Bez tego naglowka zachowane sa poprzednie statusy HTTP. Bledy autoryzacji i transportu nadal uzywaja rzeczywistych statusow.
- Timer identyfikuje kazde zadanie i ignoruje spoznione odpowiedzi; Radar, Mob Tracker i updater przedstawiaja szczegoly bledu zamiast ogolnych komunikatow. Komunikaty diagnostyczne sa ASCII i maskuja token.
- Zaktualizuj backend i pakiet do tej samej wersji; ze starszym backendem nadal dzialaja podstawowe komunikaty transportu, ale nie wszystkie szczegoly JSON.
- Kod zrodlowy bez paczki binarnej. Release Mudleta powstaje w repozytorium dystrybucyjnym zgodnie z v0.9.7.

## v0.9.7 — wydania Mudleta bez binariów w Git

- W `arkadia-bot` pozostały wyłącznie źródła Lua i generator. Go nie osadza już paczki; lokalny `go build` i bump wersji nie potrzebują pliku mpackage.
- Pobranie w panelu `/account/mudlet` (GET/HEAD po zalogowaniu) przekierowuje do stałego adresu ostatniego wydania dystrybucyjnego: https://github.com/Arkadia-RPG-MUD/arkadia-bot-mudlet/releases/latest/download/ArkadiaBot.mpackage.
- Po pushu na domyślną gałąź workflow wydaje backend (`arkadiabot-linux-amd64`, `VERSION`, `SHA256SUMS`). Następnie GitHub App wysyła do `arkadia-bot-mudlet` wyłącznie pięć źródeł Lua, generator, wersję i workflow. Publikator usuwa z bieżącej gałęzi dystrybucji stary plik `ArkadiaBot.mpackage` i `SHA256SUMS`, jeśli były śledzone. Nie przepisuje historii ani starych tagów.
- Tag dystrybucyjny uruchamia workflow, który z dokładnie otagowanych źródeł buduje paczkę w katalogu tymczasowym, weryfikuje manifest i zawartość ZIP, oblicza SHA-256 i publikuje trzy assety: `ArkadiaBot.mpackage`, `VERSION`, `SHA256SUMS`. Nie commituje żadnego wygenerowanego pliku. Ponowienie nie nadpisuje istniejących assetów; można uzupełnić brakujące pliki także w historycznych tagach.
- Patch od v0.9.6 zawiera tylko zmiany tekstowe. Po jego zastosowaniu usuń stary śledzony plik poleceniem `git rm --ignore-unmatch mudlet/ArkadiaBot.mpackage`. Nie generuj go przed commitem. W pełnym ZIP v0.9.7 nie ma tej paczki.
- `python3 scripts/bump-version.py patch` aktualizuje tylko wersję Go i Lua. Testy: `python3 scripts/test-release.py` (lokalne remotes SHA-1/SHA-256 i symulacja GitHub Release).
- Opcjonalny lokalny build wyłącznie do testów: `python3 scripts/build-mudlet-package.py /tmp/ArkadiaBot.mpackage`. Nie dodawaj jego wyniku do Git.

## v0.9.6 — router WWW i Radar w pełnym ekranie

- Router najpierw sprawdza sesję dla wszystkich ścieżek WWW, także nieznanych adresów i żądań POST. Bez ważnej sesji zwraca 303 do `/login` (bez ponawiania POST).
- Po zalogowaniu: 403 Forbidden dla istniejącej ścieżki bez uprawnień, 404 Not Found dla nieznanej ścieżki lub globalnie wyłączonego modułu. Niedostępne moduły nadal nie pojawiają się w menu. Dla dynamicznych plików Radaru autoryzacja poprzedza sprawdzenie pliku na dysku.
- Strona logowania i jej zasoby oraz `/healthz`, `/version` i podpisywane żądania Discorda pozostają publicznie osiągalne. API Mudleta nadal wymaga Bearer tokenu i zachowuje dotychczasowe kody 401/404. API odczytu Radaru używa sesji przeglądarki.
- Radar: przycisk **Pełny ekran** w pasku narzędzi. W trybie pełnoekranowym pozostają mapa, lista graczy, wybór strefy, wyszukiwanie i zoom. Wyjście tym samym przyciskiem lub Esc. Jeśli natywny Fullscreen API jest niedostępny, używany jest widok na całe okno. Aktualizacje pozycji trwają bez przeładowywania mapy.
- Testy regresji routera w Go, pełnego ekranu oraz warstwy mapy w `node internal/radar/radar_test.cjs`. Brak zmian danych i protokołu Mudleta.

## v0.9.5 — spójne menu WWW

- Jedno menu dla strony startowej, konta, timerów (aktywne wpisy, archiwum, katalog kluczy), Radaru, Mob Trackera i wszystkich stron administracyjnych.
- Menu jest renderowane na serwerze na podstawie bieżącej sesji i uprawnień; nie zawiera linków niedostępnych dla danego użytkownika. Osobny wiersz administracji jest widoczny wyłącznie dla administratora. Konfiguracja Discorda i zarządzanie mapą/mobami pojawiają się tylko, gdy odpowiednia funkcja jest dostępna.
- Aktywny ekran jest wyróżniony; nazwa konta, postać, wersja, dostęp do konta i bezpieczne wylogowanie są zawsze w tym samym miejscu. Menu zawija się na mniejszych ekranach, bez osobnego skryptu.
- Wspólny komponent: `internal/ui/navigation.go` i `internal/ui/menu.css`. Nawigacja timerów po widokach pozostaje lokalna. Formularze aktualizowane przez JS odświeżają także menu.
- Brak migracji danych i zmian API; numer Mudleta podniesiono tylko dla zachowania wspólnej wersji wydania. Publikacja po pushu na domyślną gałąź bez ręcznego tagowania (jak w v0.9.4).

## v0.9.4 — automatyczny Release i prawdziwe wykrywanie zmian WWW

- Push wersji na domyślną gałąź (`main` lub `master`) uruchamia `.github/workflows/publish-mudlet.yml` (nazwa: Publish Arkadia Bot and Mudlet releases). Numer wersji jest odczytywany z Go i Lua; muszą być identyczne. Tag zostaje automatycznie utworzony po udanych testach. Kolejny commit z tym samym numerem nie tworzy ani nie nadpisuje wydania. Nie ma automatycznego zwiększania wersji przy każdym commicie.
- Release w `arkadia-bot` zawiera `arkadiabot-linux-amd64`, `ArkadiaBot.mpackage`, `VERSION`, `SHA256SUMS` i standardowe archiwum kodu GitHuba. Workflow publikuje następnie paczkę do `arkadia-bot-mudlet` dotychczasową GitHub App. Tag utworzony z `GITHUB_TOKEN` nie uruchamia ponownie workflow; nie potrzeba drugiego tokenu dla źródła. GITHUB_TOKEN musi mieć dostęp Contents: write, a dotychczasowa aplikacja zachowuje uprawnienia do repozytorium dystrybucyjnego.
- Gdy tag istnieje i wskazuje ten sam commit, ponowienie joba sprawdza istniejące pliki i nie nadpisuje ich. Jeżeli publikacja Mudleta zakończyła się błędem już po utworzeniu tagu dystrybucyjnego, ponów jego workflow Release z odpowiednim tagiem (w repo dystrybucyjnym). Nie przesuwaj opublikowanych tagów.
- Podczas kolejnej zmiany wersji można użyć `python3 scripts/bump-version.py patch` (lub `minor`, `major`, `0.9.5`), co aktualizuje Go, Lua i osadzoną paczkę. Potem standardowy commit i `git push origin main` wystarczy. Na tej wersji nie uruchamiaj `git tag` ręcznie.
- WWW: ostrzeżenie o niezapisanych zmianach pojawia się tylko po rzeczywistej zmianie edytowalnego pola w innym formularzu. Zdarzenia autouzupełniania poza polem, zmiany przywrócone do wartości początkowej i anulowane formularze nie wywołują ostrzeżenia. Potwierdzenia operacji destrukcyjnych pozostają niezależne.
- Testy: `node internal/ui/ui_test.cjs`, `python3 scripts/test-release.py` oraz `go test ./...`.

## v0.9.3 — zapis formularzy WWW (404)

- Naprawiono wspolny `internal/ui/ui.js`: kontrolka formularza `name="action"` przeslaniala wlasciwosc DOM `form.action`, przez co przegladarka wysylala POST do `/[object%20HTMLInputElement]`. Adres i metode pobiera sie z rzeczywistych atrybutow HTML, z obsluga biezacego adresu oraz `formaction`/`formmethod` przycisku. Dotyczy dodawania kont, edycji uprawnien, hasel, tokenow, konfiguracji Discord, timerow, kluczy i mobow.
- Zachowano oryginalna nazwe pola `action`, CSRF, kontrole same-origin i wysylanie formularzy bez JS. Dodano test regresji `node internal/ui/ui_test.cjs` (bez zaleznosci).
- Backend i Mudlet maja wersje 0.9.3; nie zmieniono logiki Mudlet ani API. Po zbudowaniu backendu i restarcie odswiez panel WWW. Wydanie v0.9.3 pozwala sprawdzic automatyczny updater z v0.9.2. Główna galaz zrodlowa w aktualnej konfiguracji to `main`.

## v0.9.2 — niezalezny SHA-256 w aktualizatorze Mudleta

- SHA-256 dziala takze bez `bit32`, `bit`, `sha256sum` i zewnetrznych bibliotek: wbudowany fallback Lua. Weryfikacja nowej i poprzedniej paczki nadal jest obowiazkowa.
- GitHub VERSION sprawdzany przed autotestem SHA-256; `/bot update status` pokazuje czas sprawdzenia i wynik, nie pozostawia starej wersji po nieudanym sprawdzeniu.
- Oba workflow checkout korzystaja z v6 (obsluga Git SHA-256). Nie zmieniono protokolu API ani konfiguracji uzytkownika.
- Po opublikowaniu v0.9.2: klient z problemem SHA-256 w v0.9.0/v0.9.1 wymaga jednorazowej recznej instalacji poprawionej paczki. Usun tylko stary pakiet (nie pliki profilu/konfiguracji), nastepnie zainstaluj `ArkadiaBot.mpackage` z Release. Dalsze aktualizacje przez `/bot update now` lub ladowanie profilu.

## v0.9.1 — ergonomiczny, responsywny panel WWW

- Wspólny lokalny CSS/JS: karty na małych ekranach, czytelne akcje, spójne formularze, komunikaty zapisu i błędów. Bez bibliotek CDN. Radar zachowuje dotychczasowy renderer i mechanizm aktualizacji mapy.
- Timer: edycja pod wybranym wierszem, wyszukiwanie i filtr klucze/magia, opisy katalogowe widoczne na liście; ID egzemplarza pozostaje w edytorze. Opis klucza można poprawić również z aktywnego rejestru (zmiana wspólna dla katalogu).
- Konta: zwijane sekcje profilu, uprawnień, resetu hasła i tokenu; wyszukiwarka użytkowników. Generowany token nadal pokazywany tylko raz. Zmiana hasła wylogowuje.
- Mob Tracker: edycja istniejącej reguły i opisu/regionu lokacji bez usuwania rekordu; identyfikacja lokacji (rodzaj + ID) pozostaje stała. Operacje destrukcyjne wymagają potwierdzenia. Wersje rekordów/CSRF zachowane.
- Zapis formularzy przez fetch i podmianę aktualnej treści z serwera, bez nawigacji na początek strony. Błędy pozostawiają formularz i wpisane dane; przy konflikcie wersji odśwież dane przed ponowieniem. JavaScript nie jest konieczny do podstawowego zapisu formularzy.
- Backend i Mudlet mają wersję 0.9.1; nie zmieniono protokołu API ani logiki updatera. Workflow `.github/workflows/publish-mudlet.yml` jest dołączony. Po wdrożeniu backendu opublikuj tag `v0.9.1` w głównym repozytorium i sprawdź oba workflow. Klient v0.9.0: `/bot update check`, `/bot update now` lub ponowne otwarcie profilu.

## v0.9.0 — automatyczne aktualizacje Mudleta (GitHub Releases, wariant B)

- Pierwsza instalacja v0.9.0 musi byc reczna (v0.8.6 nie posiada updatera). Otworz Package Manager, usun stara paczke, zainstaluj `ArkadiaBot.mpackage` z Release v0.9.0. Nie usuwaj plikow `arkadia_bot_config.json` ani `arkadia_mob_visits.lua`.
- Przy `sysLoadEvent` (tylko nowe otwarcie profilu, nie `resetProfile()`), updater domyslnie sprawdza najnowszy stabilny Release i automatycznie instaluje nowsza wersje. Brak timerow okresowego odpytywania GitHuba; polaczenie z gra/GMCP nie uruchamia aktualizacji. Pierwsza instalacja w juz otwartym profilu nie sprawdza wydania automatycznie.
- `/bot update` lub `/bot update now`: sprawdz i zainstaluj nowsza wersje. `/bot update check`: tylko sprawdz. `/bot update status`: lokalna wersja, ostatnio sprawdzona wersja i stan; bez zapytania. `/bot update on|off`: zapamietaj auto-update w konfiguracji profilu (dotyczy kolejnych otwarc profilu). `/bot update help`: pomoc lokalna, takze bez tokenu.
- Updater pobiera `VERSION` z `releases/latest/download`, a pakiet i `SHA256SUMS` z konkretnego tagu. Weryfikuje semver i SHA-256, nie instaluje starszych wersji. Przed usunieciem dzialajacego pakietu pobiera i weryfikuje takze poprzednia wersje z jej tagu; brak ktoregos pliku przerywa aktualizacje bez usuwania pakietu. W razie bledu instalacji probuje przywrocic poprzedni pakiet; przy nieudanym przywroceniu zachowuje jego plik i podaje lokalna sciezke. Nie wysyla tokenu API do GitHuba. SHA-256 sprawdza integralnosc, nie jest niezaleznym podpisem wydawcy.
- Wymagany aktualny Mudlet (zalecany 4.20+), `bit32` lub `bit` i LuaFileSystem (standardowe biblioteki Mudleta). Konfiguracja, lokalne wizyty i preferencje modulow sa poza paczka. Updater nie zmienia backendu, wymaga zachowania zgodnosci API kolejnych wydan. Testy Lua symuluja funkcje instalacji Mudleta; instalacja w prawdziwym kliencie wymaga testu.
- Publikacja: `./scripts/publish-mudlet.sh` (wariant B) tworzy commit i tag v0.9.0 w `Arkadia-RPG-MUD/arkadia-bot-mudlet`, GitHub Actions publikuje Release. Poprawiony workflow zawiera `workflow_dispatch` i uzupelnianie brakujacych assetow bez nadpisywania istniejacych. Jezeli push tagu nie uruchomi workflow, uruchom go recznie na masterze z `tag=v0.9.0`. Sprawdz, czy Release posiada wszystkie trzy assety: `VERSION`, `SHA256SUMS`, `ArkadiaBot.mpackage`.
- Test rzeczywistej aktualizacji: zainstaluj v0.9.0 z opublikowanego Release, nastepnie opublikuj kolejne wydanie (np. v0.9.1) i otworz ponownie profil lub wykonaj `/bot update now`. Samo przejscie z v0.8.6 do v0.9.0 nie moze byc automatyczne. Backend v0.9.0 ma ten sam kontrakt API co v0.8.6; warto wdrozyc go, aby wersje, pomoc i paczka osadzona w WWW byly spojne.

## v0.8.6 — domyslne podswietlanie mobow

- Mob Tracker i podswietlanie lokacji sa domyslnie wlaczone; Radar pozostaje domyslnie wylaczony. Nowe profile i konfiguracje bez pola `mob_map` otrzymuja `true`. Wczesniej zapisane `false` jest zachowane (wlacz przez `/mob map on`, jesli chcesz zmienic preferencje). Podswietlenia pojawiaja sie po synchronizacji katalogu, przy aktywnym i dozwolonym module. Pakiet klienta jest zgodny z serwerem v0.8.5.

## v0.8.5 — zapamietane stany modulow i automatyczna synchronizacja

- Domyslnie Mob Tracker jest wlaczony, podswietlanie mobow i Radar sa wylaczone. `/mob on|off`, `/mob map on|off`, `/radar on|off` (takze pelne komendy `/bot`) zapisuja preferencje w `arkadia_bot_config.json`. `/mob status`, `/radar status`, `/mob map status` wyswietlaja stan. Wylaczenie przy rozlaczeniu lub odinstalowaniu nie zmienia preferencji. Stare konfiguracje bez tych pol otrzymuja wartosci domyslne.
- Przy pierwszym GMCP `gmcp.objects.nums` z rozpoznana lokacja w nowej sesji pakiet sprawdza uprawnienia konta (`info modules`), po czym uruchamia tylko dozwolone i wlaczone moduly. Przy instalacji w trakcie gry korzysta z aktualnego snapshotu mappera, jesli jest dostepny. Przy braku tokenu lub dostepu nie uruchamia modulow. Radar pozostaje opt-in; zapisane ON oznacza automatyczne udostepnianie pozycji przy nastepnym logowaniu.
- Mob Tracker od razu pobiera katalog i reguly, ponawia synchronizacje co 60 s podczas dzialania i pozwala na reczne `/mob sync`. Start i reczna synchronizacja pokazuja poczatek i wynik (liczbe lokacji i regul), okresowa jest cicha przy sukcesie. Zgloszenie nowej lokacji wyswietla nazwe, ID i region dopiero po potwierdzeniu przez serwer; duplikat nie wyswietla komunikatu. Dane wizyt pozostaja wylacznie lokalne.
- Wymagany serwer v0.8.5 (nowe API listy uprawnien i szczegoly potwierdzonych obserwacji) oraz pakiet Mudleta v0.8.5. Bez zmian .env, tokenu, formatu bazy mobow lub komend Discorda. Przed instalacja odinstaluj stary pakiet; dotychczasowe reczne skrypty i aliasy nadal musza byc wylaczone.

## v0.8.4 — pomoc, skroty Mudleta i zwarta lista timerow

Ta sekcja ma pierwszenstwo przed historycznymi instrukcjami v0.8.3 i starszymi.

- `/bot help` pobiera pomoc dla aktualnie dostepnych modulow konta; `/bot timer help`, `/bot map help`, `/bot mob help`, `/bot info help` wyswietlaja pomoc wybranego modulu. `/bot config help` dziala rowniez bez tokenu. Pomoc modulow wymaga serwera v0.8.4, nie ujawnia modulow bez uprawnien. Bez skonfigurowanego konta pomoc ogolna wyswietla tylko instrukcje konfiguracji.
- `/mob` = `/bot mob list`, `/mob wiwerna` = `/bot mob list wiwerna`, `/mob on|off|sync|reset|import|help`, `/mob map on|off`. `/radar` = `/bot map status`; `/radar on|off|status|help`. Trzy rozlaczne aliasy z jednego pakietu, jeden dispatcher. Starsze reczne aliasy/skrypty musza pozostac wylaczone.
- `/bot timer list` i `archive` wyswietlaja tylko PRZEDMIOT, POZOST. h, WYGASA, WSPOLNY (w archiwum rowniez status). Klucze zlote, magia niebieska; klikalne nazwy kluczy pozostaja. ID egzemplarzy pozostaja w szczegolach, WWW i Discordzie. Dane na serwerze bez zmian.
- Wdroz patch v0.8.3 -> v0.8.4, `go test -race ./...`, `go vet ./...`, `make build OUTPUT=arkadiabot.new`, podmien binarke przy zatrzymanej usludze. Odinstaluj poprzedni pakiet Mudleta i zainstaluj nowy z `/account`. Nie zmieniaj tokenu, .env ani komend Discorda.

## v0.8.3 — jeden alias i usunięcie podwójnej obsługi w Mudlecie

Pakiet sam rejestruje **jeden** alias `/bot`. Nie tworzy już skrótów `/mob`, `/mob_*`, `/radar`. Przy ponownym ładowaniu sprząta własne aliasy, handlery i timery; zatrzymuje również wykryty stary tracker `mob_tracker` (wariant v3.3 z wcześniejszej migracji) bez usuwania jego plików. Nie może bezpiecznie usuwać ręcznie utworzonych aliasów ani trwale wyłączać samodzielnych skryptów w profilu. Przed instalacją:

1. Wyłącz lub usuń stary samodzielny Mob Tracker i ręcznie instalowane `arkadia_bot.lua`, `arkadia_config.lua`, `arkadia_radar.lua`, `arkadia_mob.lua`. W edytorze **Aliases** wyłącz własny stary alias `/bot`, a także stare `/mob` lub `/radar`, jeśli zostały ręcznie utworzone. Nie wyłączaj podstawowego pakietu Arkadii ani `/idz`.
2. W Package Manager usuń poprzedni pakiet ArkadiaBot. Zamknij i uruchom ponownie profil Mudleta (usuwa pozostałe dynamiczne handlery starego skryptu), następnie zainstaluj tylko jeden nowy pakiet. Konfiguracja pozostaje w `arkadia_bot_config.json`.
3. Sprawdź `/bot config status` (jedna odpowiedź), `/bot info version` (jedna linia wersji klienta i jedna serwera) oraz `/bot mob on`, `/bot mob list`. Samo `/mob` nie należy już do pakietu. Jeśli stary alias nadal działa, wyłącz jego źródło w profilu.

Katalog mobów i reguły nadal pochodzą tylko z serwera. Lokalny `arkadia_mob_visits.lua` zawiera wyłącznie czasy wizyt według rodzaju i ID lokacji, zgodnie z pierwotnym projektem. Stare pliki `mob_targets.lua`, `mob_targets_global.lua`, `mob_descriptions_global.lua`, `mob_tracker_settings.lua` nie są używane przez nowy tracker do tworzenia tabeli; można je zachować jako kopię, nie są automatycznie usuwane. Opcjonalny `/bot mob import` importuje jedynie prywatne czasy wizyt. `/bot mob reset` czyści tylko te czasy. Moduł nie migruje automatycznie starej globalnej bazy lokacji.

Wgraj nowy pakiet bez zmiany serwera, aby od razu naprawić klienta. Aktualizacja Go do 0.8.3 jest potrzebna, by `/account` udostępniało nowy pakiet i by wersja serwera była zgodna; API pozostaje bez zmian. Nie wymaga zmiany `.env`, tokenów, katalogu mobów ani rejestracji Discorda.

## v0.8.1 — postacie, konfiguracja Discorda i wspólny pakiet Mudleta

**Ta sekcja ma pierwszeństwo przed historycznymi instrukcjami v0.8.0 i starszymi.**

### Konta i tokeny

- Administrator w `/admin` może ustawić imię postaci (opcjonalne, unikalne bez rozróżniania wielkości liter) oraz Discord User ID. Radar identyfikuje sesję po koncie, lecz wyświetla przypisaną postać; jeśli nie ma imienia, pokazuje login. Zmiana imienia pojawia się w następnym odświeżeniu Radaru.
- Jeden aktywny token na konto, wspólny dla wszystkich przydzielonych modułów. W `/account` generuj, kopiuj i unieważniaj token. Administrator ma te same operacje dla kont użytkowników. Sekret jest wyświetlany tylko przy generowaniu, a na serwerze pozostaje hash. Aby wygenerować nowy token, najpierw unieważnij stary. Przy pierwszym odczycie bazy ze starszej wersji, dla każdego konta z wieloma tokenami zachowujemy najnowszy według `created`; pozostałe są unieważniane. Przed aktualizacją zrób kopię kont. Token jedyny lub najnowszy nie zmienia się.
- Discord User ID pozostaje opcjonalną informacją powiązaną z kontem, ale **Discord nie wymaga konta WWW**. Autoryzacja Discorda jest niezależna: serwer + przynajmniej jedna rola. Nawet zablokowanie konta WWW nie odbiera uprawnień wynikających z roli Discorda — należy usunąć rolę. Token API nie zyskuje dostępu z ról Discorda.

### Konfiguracja Discorda

`/admin/discord` — ustawienia dostępne tylko administratorowi. Formularz ma kontrolę CSRF; ID są ciągami cyfr, nie liczbami JavaScript (snowflakes). Po pierwszym zapisie `DISCORD_SETTINGS_FILE` (domyślnie `discord-settings.json` obok `DATA_FILE`) ma pierwszeństwo przed wartościami z `.env`. Aplikacja nie zapisuje `.env`. Zmiany zaczynają obowiązywać po `sudo systemctl restart arkadiabot`. Jeśli zmieniono ID serwera, zarejestruj komendy `./arkadiabot register-discord` z załadowanym `.env`. Rejestrator również czyta zapisane ustawienia. Sekrety i ustawienia globalne `DISCORD_APP_ID`, `DISCORD_PUBLIC_KEY`, `DISCORD_BOT_TOKEN`, `DISCORD_BOARD_ENABLED` i harmonogram przypomnień nadal w `.env`.

Przykład inicjalizacji `.env` dla WKS (jeśli nie zapisano jeszcze konfiguracji przez WWW):

```ini
DISCORD_GUILD_ID=1307064927025893436
DISCORD_ROLE_IDS=1308433936711553085,1580976246643499243,1307778041501450240,1307782886900109403,1307784690580848660
DISCORD_CHANNEL_ID=1307065250084028487,1307065380782735370
DISCORD_PUBLIC_CARDS=true
DISCORD_REMINDER_CHANNEL_ID=1307064927529467976
DISCORD_BOARD_ENABLED=true
# DISCORD_SETTINGS_FILE=data/discord-settings.json
```

Przy dwóch kanałach bot prowadzi osobne rejestry kluczy i magii. Z jednym kanałem wyświetla wspólną tabelę. Od v0.10.11 każdy rejestr wraca na koniec rozmowy i każda nowa karta trafia na właściwy kanał. `DISCORD_PUBLIC_CARDS` dotyczy tylko starszego trybu bez rejestru. Na kanałach rejestrów włącz **View Channel**, **Read Message History**, **Send Messages** i **Embed Links**. Opcjonalny kanał przypomnień o wygasaniu wymaga osobnego uprawnienia do wzmianki `@here`.

Pliki stanu rejestrów: `<DISCORD_BOARD_STATE>.<channel-id>.json`. Pierwszy start przejmuje istniejący Message ID z poprzedniego pliku, jeżeli kanał jest zgodny. Nie usuwamy automatycznie wiadomości z dawnych kanałów; usuń nieaktualne tabele ręcznie, jeśli zmieniono kanał. Stan przypomnień zachowuje historię wysłanych progów także po zmianie kanału.

### Instalacja Mudleta

1. Wyłącz stare ręcznie zainstalowane skrypty Arkadia Bot/Radar/Mob Tracker oraz ich alias `/bot` (nie wyłączaj bazowych skryptów Arkadii). Zachowaj prywatny plik wizyt. Usuń poprzedni pakiet ArkadiaBot przed instalacją nowego.
2. Pobierz `ArkadiaBot.mpackage` z `/account` (przekierowanie do ostatniego Release w repozytorium dystrybucji) i zainstaluj przez **Package Manager → Install**. Jeden pakiet zawiera Timer, Radar, Mob Tracker, komendy i konfigurację. Nie trzeba edytować Lua.
3. W lokalnym oknie poleceń Mudleta, w podanej kolejności:

```text
/bot config server https://ADRES_SERWERA.com
/bot config token TOKEN
/bot config status
/bot info version
/bot timer list
/bot map on
/bot mob on
```

Konfiguracja zapisuje się lokalnie w `arkadia_bot_config.json` w katalogu profilu Mudleta. Nie udostępniaj tego pliku ani historii poleceń z tokenem. Skrypt nie wyświetla tokenu w odpowiedzi. Zmiana adresu serwera usuwa zapisany token (aby nie przekazać go innemu hostowi) i zatrzymuje udostępnianie; skonfiguruj token ponownie, a potem włącz Radar/Mob. `/bot config clear` usuwa lokalny token; nie unieważnia go na serwerze. Własne wizyty Mob pozostają w `arkadia_mob_visits.lua`. Pakiet nie zawiera sekretów. Ustawienia są zachowane po przeinstalowaniu pakietu.

Pakiet jest osadzony w binarce Go; Python 3 jest potrzebny wyłącznie do jego regeneracji przez dewelopera po zmianie skryptów: `python3 scripts/build-mudlet-package.py`. Gotowy pakiet w repozytorium wystarcza do kompilacji i instalacji.

### Wdrożenie

Zrób prywatną kopię `.env` i `data/`, w szczególności `accounts.json`, `timers.json`, `keys.json` i stanów Discorda. Zastosuj patch z v0.8.0. Jeżeli w `.env` masz już dwa kanały, formularz odziedziczy je przy pierwszym uruchomieniu. Wykonaj `go test -race ./...`, `go vet ./...` i `make build OUTPUT=arkadiabot.new`; zatrzymaj usługę, podmień binarkę i uruchom. Zaloguj się, sprawdź `/admin/discord` i przypisz imiona postaci. Po zapisie ustawień zrestartuj usługę. Nie trzeba ponownie pobierać renderera DAT ani rejestrować komend przy niezmienionym Guild ID. Testy lokalne obejmują mock Discord API, dostęp do panelu, migrację tokenów, nazwę na Radarze, konfigurację Lua i składnię pakietu. Import do rzeczywistego Mudleta i publikację na działającym Discordzie sprawdź po wdrożeniu.

---

## v0.8.0 — konta, uprawnienia i Mob Tracker (historyczna instrukcja migracji)

**Przeczytaj przed wdrożeniem.** W wersji 0.8.0 uwierzytelnianie WWW i API jest wspólne dla wszystkich modułów. Poniższe starsze instrukcje dotyczące `API_TOKEN`, `RADAR_VIEW_USER`, `RADAR_VIEW_PASSWORD`, `RADAR_PLAYERS_FILE` i HTTP Basic Auth są historyczne i nie obowiązują w nowej wersji. Nie usuwaj istniejących danych timerów, kluczy, mapy, stanu wiadomości i przypomnień.

### Migracja na Ubuntu

1. Zrób kopię `.env` i całego `data/` przy zatrzymanym bocie, przechowuj ją prywatnie (zawiera sekrety). Wdróż kod v0.8.0. Nie nadpisuj katalogu kluczy.
2. W `.env` pozostaw dotychczasowe `WEB_USER` i `WEB_PASSWORD` (minimum 16 znaków). Przy pierwszym uruchomieniu zostanie z nich utworzone pierwsze konto administratora. Przy następnych startach hasło pochodzi wyłącznie z pliku kont, a nie `.env`.
3. Opcjonalnie dopisz `ACCOUNTS_FILE=data/accounts.json`, `MOB_FILE=data/mobs.json`, `MOB_ENABLED=true` (domyślnie true; domyślne ścieżki są obok `DATA_FILE`). Katalog musi być zapisywalny przez usługę systemd. Własne pliki kont i mobów zawsze poza Gitem.
4. Zbuduj (`go test ./...`, `go vet ./...`, `make build OUTPUT=arkadiabot.new`), zatrzymaj usługę, podmień binarkę i uruchom. Zaloguj się przez **HTTPS** pod `/login`. Cookie sesji jest Secure, HttpOnly, SameSite=Strict; po HTTP w normalnej przeglądarce logowanie nie będzie trwałe. Reverse proxy musi przekazywać Host i całe ścieżki aplikacji.
5. W `/admin` przypisz swojemu kontu Discord User ID i utwórz konta członków, nadaj im moduły oraz (jeśli używają Discorda) przypisz ich Discord User ID. Użytkownik dostaje hasło początkowe i może je zmienić w `/account`. Nie ma samodzielnej rejestracji.
6. Każdy użytkownik generuje token w `/account` (lub administrator w `/admin`). Warto mieć osobny token na każde urządzenie. Wklej go do `ArkadiaBot.token`, `ArkadiaRadar.token` i `ArkadiaMob.token` (lub pozwól Mob Trackerowi użyć tokenu ArkadiaBot). Stare wspólne tokeny i tokeny radar-players.json NIE są akceptowane. Dane z pliku radar-players.json nie są importowane automatycznie; nazwa na radarze to login konta, nie dowolna nazwa zgłoszona przez klienta. Stare klucze w `.env` można po migracji usunąć.
7. Sprawdź dostęp na Discordzie. Nadal obowiązują `DISCORD_GUILD_ID`, `DISCORD_ROLE_IDS`; wymagane jest również powiązanie Discord User ID i dostęp do `timer`. Nie trzeba rejestrować slash commands ponownie. Publiczne wiadomości rejestru i przypomnień nadal widzi każdy z dostępem do odpowiednich kanałów Discord — ustaw uprawnienia View Channel zgodnie z polityką dostępu do modułu. Bot nie może ukryć istniejących wiadomości/definicji komend per konto WWW.
8. Zaktualizuj `mudlet/arkadia_bot.lua`, dodaj `mudlet/arkadia_mob.lua`, wyłącz poprzedni tracker i jego aliasy. Radar Lua nie wymaga zmiany kodu, jedynie tokenu. Hasło do WWW, token API i token bota Discord to różne sekrety.

### WWW i API

`/` menu modułów widocznych dla danego konta; `/timer` timery i katalog kluczy; `/radar` mapa; `/mobs` katalog mobów; `/account` własne konto, zmiana hasła, generowanie/unieważnianie tokenów; `/admin` administracja kontami, uprawnieniami i tokenami; `/admin/mobs` zarządzanie lokalizacjami i regułami.

WWW: bez ważnej sesji 303 do /login, brak uprawnień do istniejącego zasobu 403, nieznana ścieżka lub moduł globalnie wyłączony 404. API Mudleta nadal zwraca 401 bez prawidłowego tokenu i 404 przy braku uprawnień. Token dziedziczy aktualne uprawnienia konta na każdym żądaniu. Hasła są zapisywane jako PBKDF2-HMAC-SHA256 (600000 iteracji, losowa sól), tokeny jako SHA-256 losowego 256-bitowego sekretu; sekret wyświetlany tylko przy generowaniu. Sesje przechowywane są w RAM, wygasają po 12 h lub restarcie. Zmiana własnego hasła kończy sesje, lecz nie unieważnia indywidualnych tokenów; reset przez administratora i wyłączenie konta unieważniają tokeny. Formularze mają kontrolę pochodzenia i CSRF. Administrator ma wszystkie włączone moduły. Pierwsze konto admina nie może zostać wyłączone w WWW. Kopia accounts.json jest niezbędna dla odzyskania kont; zmiana WEB_PASSWORD po bootstrapie nie resetuje hasła.

### Mob Tracker

Katalog `mobs.json` zawiera jedynie reguły i wspólne lokacje (rodzaj + ID, przykładowy opis i region). Nie zapisuje nazw obserwatorów, godzin odwiedzin, historii ruchu ani ostatnich wizyt. Dane są agregowane po rodzaju i lokacji. Znana lokacja nie oznacza, że mob jest teraz obecny. Reguła word dopasowuje całe słowo, exact pełny opis; exact ma pierwszeństwo. Startowe reguły przepisane z aktywnych wpisów starego skryptu; `pukacz` pozostaje wyłączony. Administrator może dodawać/zmieniać reguły, dodawać lub poprawiać lokacje, kasować pojedyncze wpisy lub wszystkie (potwierdzenie CLEAR). Zmiana wersji katalogu odrzuca spóźnione raporty. Nowe wykrycia mogą ponownie utworzyć skasowane lokacje; aby zapobiec ponownemu zbieraniu, usuń regułę.

Mudlet: konfiguracja URL `/api/v1/mob` i osobistego tokenu, opcjonalne dziedziczenie z ArkadiaBot. `/mob_on`, `/mob_off`, `/mob [rodzaj]`, `/mob_sync`, `/mob_mapa on|off`, `/mob_reset` (tylko prywatne wizyty), `/mob_import` (jednorazowy import prywatnych czasów z `mob_targets.lua`). Odpowiedniki `/bot mob on|off|list|sync|map|reset|import`. Lista sortowana rosnąco po odległości mappera; nazwy klikalne (`/idz ID`). Po zmianie lokacji skrypt czeka na nowe GMCP Objects, następnie skanuje obiekty ATEAM. Lokacje i reguły odświeżane co 60 s; nowe wykrycia są wysyłane niezwłocznie, bez prywatnych dat. Katalog jest stronicowany, aby nie przekroczyć ograniczenia długości odpowiedzi Mudleta. Nie ma lokalnej trwałej kopii katalogu; tylko `arkadia_mob_visits.lua` (w profilu) zapisuje ostatnią wizytę dla rodzaju+ID. Baza globalna starego trackera nie jest automatycznie przenoszona na serwer. Tracker startuje wyłączony; po połączeniu `/mob_on`, po rozłączeniu zatrzymuje się. W razie braku dostępu lub błędu pobierania katalog jest ukrywany i skrypt nie wysyła wykryć do czasu poprawnego odświeżenia. Podświetlenia mappera są opcjonalne i mogą kolidować z innymi skryptami podświetlającymi te same pokoje.

- `GET /api/v1/mob/state?section=rules|locations&offset=0` — paginowany katalog, odpowiedź `{revision, items, next}` (`next=-1` kończy).
- `POST /api/v1/mob/observe` — `{revision,room_id,region,descriptions:[...]}`. Serwer weryfikuje reguły, deduplikuje. Uwierzytelnienie Bearer osobistego tokenu.

Nie dodano komend Mob Trackera na Discordzie: ten moduł używa WWW i Mudleta. Testy integracyjne na rzeczywistym Mudlecie, Discordzie oraz reverse proxy należy wykonać po migracji. Upewnij się, że działanie automatycznego wykrywania pozostaje zgodne z zasadami gry.

---

**Dalsze sekcje dokumentują poprzednie wersje; nowe zasady kont i tokenów powyżej mają pierwszeństwo.**

## v0.7.0 — radar (moduł Mapa)

Radar działa w tym samym procesie Go, ale ma niezależne endpointy i uprawnienia. Domyślnie wyłączony. Udostępniane są wyłącznie bieżące lokacje postaci uczestników; nie ma historii ruchu, żadnych danych GPS ani publikacji pozycji na Discordzie. Dane pozycji są w RAM, przeterminowane znikają z listy po TTL, restart zeruje listę. Każdy gracz musi świadomie włączyć radar po zalogowaniu do gry.

### 1. Mapa

Serwer pobiera oryginalny `map_master3.dat` z najnowszego stabilnego Release repozytorium https://github.com/Delwing/arkadia-mapa. Mapa jest dekodowana w pamięci przeglądarki przez `mudlet-map-binary-reader`, a renderowana przez `mudlet-map-renderer` Delwinga. Zachowane zostają dane kolorów, etykiet, symboli i przejść. Interfejs radaru jest własny, nie jest kopią całej strony Delwinga. Nie ma połączeń do zewnętrznych usług z przeglądarki. Pozycje graczy są nakładane w lokalnej warstwie. Instalacja gotowych plików JavaScript opisana w sekcji v0.7.3 poniżej. Stary `radar-map.json` nie jest używany, ale nie jest usuwany (rollback).

### 2. Konta uczestników

Utwórz `data/radar-players.json` z mapowaniem nazwy postaci na indywidualny, losowy token. Wygeneruj każdy token osobno przez `openssl rand -hex 32`. Przykład struktury (podmień oba placeholdery):

```json
{"Obsydian":"TOKEN_OBSYDIAN", "Dymes":"TOKEN_DYMES"}
```

`chmod 600 data/radar-players.json`. Plik musi być czytelny dla użytkownika usługi (`felixd` w aktualnym wdrożeniu). Nie dodawaj go do Git ani nie przesyłaj publicznie. Każdy token tylko do jednej postaci, nie używaj API_TOKEN timerów, hasła WWW ani tokenu Discorda. Nazwa postaci jest przypisana na serwerze, nie podawana przez klienta. Zmiana listy uczestników wymaga restartu usługi. Token uczestnika pozwala tylko aktualizować jego własną pozycję; nie daje dostępu do odczytu radaru ani timerów. Nie jest to kryptograficzny dowód pozycji w grze: klient zgłasza ID samodzielnie.

### 3. .env

Dopisz do istniejącego pliku (w aktualnym wdrożeniu `/home/discord/arkadia-bot/.env`):

```ini
RADAR_ENABLED=true
RADAR_MAP_FILE=data/map_master3.dat
RADAR_PLAYERS_FILE=data/radar-players.json
RADAR_VIEW_USER=radar
RADAR_VIEW_PASSWORD=WPISZ_ODREBNE_LOSOWE_HASLO
RADAR_TTL_SECONDS=90
RADAR_MAP_AUTO_UPDATE=true
```

Wygeneruj hasło `openssl rand -hex 32`; musi mieć minimum 16 znaków i różnić się od hasła administratora. RADAR_VIEW_USER też musi być inny niż WEB_USER. Hasło radaru daje wyłącznie dostęp do `/radar` i jego API odczytu, nie do panelu administracyjnego. Administrator może otworzyć radar swoim loginem. Hasło współdzielone dla uprawnionych czytelników to rozwiązanie MVP, bez integracji Discord OAuth. Rotuj je po odejściu członka gildii. Dostęp wyłącznie przez istniejący HTTPS reverse proxy; nie udostępniaj portu Go bezpośrednio. Zegar klienta i serwera powinien być zsynchronizowany (aktualizacje spoza okna ±2 min są odrzucane).

### 4. Mudlet uczestnika

W osobnym Script poza pakietem Arkadii wklej `mudlet/arkadia_radar.lua`, zmień `url` na właściwy HTTPS adres `/api/v1/map/position` i wpisz własny token. Dla integracji z istniejącym aliasem `/bot` podmień również `mudlet/arkadia_bot.lua`, zachowując URL oraz token timerów. Nowy skrypt można też stosować samodzielnie przez `/radar on`, `/radar off`, `/radar status` (automatyczny alias). Po zalogowaniu do gry:

```
/bot map on
/bot map status
/bot map off
```

Skrypt odczytuje getPlayerRoom() co 0,5 s; wysyła zmianę ID i heartbeat co 20 s, nie wysyła komend do gry. Sprawdza getConnectionInfo(), przerywa przy rozłączeniu, zamknięciu profilu oraz ponownym połączeniu. Na nową sesję wymagane jest ponowne opt-in. Przy braku potwierdzonego połączenia/odpowiedzi znacznik znika maksymalnie po TTL liczonym od ostatniego przyjętego raportu. Używa zegara getEpoch(), a serwer odrzuca spóźnione aktualizacje w ramach życia procesu. Nie ustalono dedykowanego eventu konkretnej wersji skryptów Arkadii; odczyt stanu mappera trzeba sprawdzić w działającym Mudlecie (`lua echo(tostring(getPlayerRoom()))` podczas ruchu). Czyste ASCII w komunikatach. Mudlet 4.12+.

### 5. Uruchomienie i WWW

`go test -race ./...`, `go vet ./...`, `make build`, restart istniejącej usługi. Aktualizacja nie wymaga zmiany komend Discorda ani usługi systemd, o ile wskazane pliki są czytelne i proxy przekazuje wszystkie ścieżki. Zakładka Radar pojawi się w panelu WWW po włączeniu. Bezpośredni adres: `https://TWOJA_DOMENA/radar`.

Mapa pokazuje wszystkich aktywnych uczestników w wybranej strefie i na wybranym poziomie; panel boczny pokazuje także osoby w pozostałych strefach. Kliknięcie gracza przełącza strefę/poziom, opcjonalne śledzenie centruje mapę po jego ruchu. Gracze w jednej lokacji mają wspólny znacznik z nazwami. Aktualizacja co 2 s przez HTTP (bez WebSocket). Można zmieniać skalę, przesuwać mapę i wyszukiwać lokację po ID. Brak połączenia z API usuwa wyświetlane pozycje.

Endpointy: `POST /api/v1/map/position` z Bearer tokenem uczestnika, JSON `{"active":true,"room_id":123,"seq":1700000000000}` (seq to bieżące milisekundy Unix, monotoniczne w ramach klienta), `active:false` wyłącza pozycję. `GET /api/v1/map/players`, `GET /api/v1/map/status` i `/radar/map_master3.dat` wymagają Basic Auth radaru lub administratora. Strefy i lokacje są odczytywane w przeglądarce z DAT. Aktualizacje nie przechodzą przez ogólny router timerów, żeby wspólny API_TOKEN nie umożliwiał podszywania się pod uczestników. Wersja MVP nie wprowadza komend Discorda dla mapy. Należy potwierdzić zgodność udostępniania pozycji z zasadami gry przed użyciem przez gildię.

Źródła techniczne: https://github.com/Delwing/arkadia-mapa, https://github.com/Delwing/mudlet-map-renderer, https://wiki.mudlet.org/w/Manual:Mapper_Functions, https://wiki.mudlet.org/w/Manual:Networking_Functions. Kod warstwy radaru jest własny; gotowe biblioteki i mapę pobiera się ze źródeł upstream. Testy Go i mock Mudleta nie zastępują testu z rzeczywistą mapą i klientem.

## Aktualizacja v0.5.1 → v0.6: alarmy i Mudlet

Dodaj poniższe ustawienia do rzeczywistego pliku środowiska usługi (np. `/etc/arkadiabot.env`), zachowując istniejące wartości i dane:

```ini
DISCORD_REMINDER_CHANNEL_ID=
REMINDER_ENABLED=true
REMINDER_HOURS=1,6,12,24,48
REMINDER_KINDS=key
REMINDER_QUIET_START=23:00
REMINDER_QUIET_END=06:00
REMINDER_STATE_FILE=/var/lib/arkadiabot/reminders.json
```

Wpisz ID kanału alarmów. Puste ID lub `REMINDER_ENABLED=false` wyłącza alarmy. Bot musi mieć token oraz uprawnienia View Channel, Send Messages i Mention @everyone, @here, and All Roles w tym kanale. Nie potrzebuje Administratora ani Gateway. Możesz użyć innego kanału niż rejestr. Alarm zaczyna się od `@here`; dane użytkownika nie mogą generować dodatkowych pingów.

Worker sprawdza aktywne rekordy co minutę, według realnych godzin do wygaśnięcia. Domyślnie alarmy tylko dla kluczy; `REMINDER_KINDS=key,magic` włącza również magię. Progi to oddzielone przecinkiem liczby całkowite 1–8760, kolejność dowolna. Każdy próg wysyłany maksymalnie raz w normalnej pracy, dla danej daty wygaśnięcia. Jeśli kilka progów minęło (cisza nocna, restart, awaria), wysyłany jest jedynie najpilniejszy aktualny próg, nigdy alarm po wygaśnięciu. Przy zmianie daty wygaśnięcia alarmy są liczone od nowa; zmiana opisu/lokalizacji nie resetuje stanu. Cisza nocna od 23:00 włącznie do 06:00 wyłącznie w APP_TZ, również przy zmianie czasu letniego. Równe godziny wyłączają ciszę. Przy błędzie Discorda worker próbuje ponownie w kolejnym cyklu. Stan potwierdzonych wysyłek jest zapisywany atomowo; plik musi być zapisywalny i zachowany podczas aktualizacji. Discord nonce zabezpiecza przed krótkotrwałymi powtórkami po błędach sieciowych; nie jest gwarancją exactly-once przy awarii procesu między wysłaniem a zapisem stanu. Nie uruchamiaj dwóch instancji na tych samych danych. Po zmianie kanału użyj odrębnego pliku stanu (nowy kanał będzie miał własne alarmy). Domyślna ścieżka bez REMINDER_STATE_FILE to DATA_FILE + `.reminders.json`.

```sh
go test -race ./...
go vet ./...
make build
sudo systemctl stop arkadiabot
# Zrób kopię danych, katalogu kluczy, stanu wiadomości i stanu alarmów (jeśli istnieje).
sudo install -m 755 arkadiabot /opt/arkadiabot/arkadiabot
sudo systemctl start arkadiabot
sudo journalctl -u arkadiabot -n 50 --no-pager
```

Podmień skrypt `mudlet/arkadia_bot.lua`, zachowując URL oraz token. Alias pozostaje bez zmian. Wszystkie komunikaty bota, również błędy API, opisy i podpowiedzi linków, są prezentowane jako ASCII. Polskie znaki są transliterowane; inne nieobsługiwane znaki są zastępowane `?`. Dane na serwerze pozostają bez zmian. Wiersze kluczy są złote, magii niebieskie; klikalne nazwy zachowują nawigację. Test w interpreterze Lua: z katalogu projektu `lua mudlet/arkadia_bot_test.lua` (symulowane funkcje Mudlet). Nie trzeba ponownie rejestrować komend Discord.

## Aktualizacja z v0.4

1. Zbuduj nową wersję: `go test -race ./...`, `go vet ./...`, `make build`.
2. Zatrzymaj usługę i zachowaj kopie `DATA_FILE`, katalogu kluczy oraz `DISCORD_BOARD_STATE`. Nie usuwaj pliku stanu wiadomości.
3. Jeśli poprzedni `KEY_CATALOG_FILE` wskazuje na `/opt/arkadiabot/config/keys.json`, przenieś **aktualny** katalog do zapisywalnego katalogu usługi (systemd ma `ProtectSystem=strict`). Przykład, tylko jeśli plik docelowy jeszcze nie istnieje:

```sh
sudo install -d -o arkadiabot -g arkadiabot -m 700 /var/lib/arkadiabot
sudo test -e /var/lib/arkadiabot/keys.json || sudo install -o arkadiabot -g arkadiabot -m 600 /opt/arkadiabot/config/keys.json /var/lib/arkadiabot/keys.json
sudoedit /etc/arkadiabot.env
```

```ini
KEY_CATALOG_FILE=/var/lib/arkadiabot/keys.json
ARCHIVE_DAYS=7
DISCORD_BOARD_ENABLED=true
DISCORD_BOARD_STATE=/var/lib/arkadiabot/discord-board.json
```

Zachowaj dotychczasowe wartości zmiennych i ścieżkę board state, jeśli różnią się od przykładu. Katalog nadrzędny musi być zapisywalny przez użytkownika usługi, ponieważ zapis jest atomowy (plik tymczasowy + rename). Jeżeli `KEY_CATALOG_FILE` jest już ustawiony na zapisywalną ścieżkę, pozostaw go. Jeśli zmienna nie jest ustawiona, przy pierwszym uruchomieniu tworzona jest kopia domyślnego katalogu w `keys.json` obok `DATA_FILE`; istniejący plik nie jest nadpisywany. Nie ustawiaj jawnej ścieżki do nieistniejącego pliku.

4. Zainstaluj binarkę i uruchom usługę:

```sh
sudo install -m 755 arkadiabot /opt/arkadiabot/arkadiabot
sudo systemctl start arkadiabot
sudo journalctl -u arkadiabot -n 50 --no-pager
```

Dla historycznej aktualizacji v0.4 → v0.5 nie trzeba było ponownie rejestrować komend Discord ani podmieniać skryptu Mudlet. Układ wiadomości zmieni się przy pierwszej synchronizacji po restarcie. WWW → Katalog kluczy → Edytuj. Zapis działa natychmiast we wszystkich interfejsach i przeżywa restart; nazwa/typ klucza pozostają niezmienne. Uprawnienie do edycji katalogu ma użytkownik uwierzytelniony przez WEB_USER/WEB_PASSWORD, nie posiadacz API_TOKEN ani roli Discorda. Aktualizacja katalogu nie jest komendą modułu timer. Formularz chroni przed cross-origin POST oraz nadpisaniem równoległej edycji. Nie edytuj jednocześnie pliku ręcznie i przez WWW.

### Rejestr na Discordzie

Na każdym kanale bot utrzymuje jedną bieżącą tabelę. Od v0.10.11 przenosi ją pod najnowsze wiadomości. Utrata pliku stanu może pozostawić starą kopię na kanale. Zachowuj plik razem z bazą. Uruchamiaj jedną instancję na danym zestawie plików.

Każdy z dostępem do tabeli może przełączać strony. Zmiany wymagają roli z `DISCORD_ROLE_IDS`. Na stronie mieści się do 5 pozycji. Automatyczna aktualizacja wraca do pierwszej strony. Nazwy kluczy z ustawionym ID lokacji otwierają mapę. Pełne dane dłuższych pozycji są dostępne przez `/bot timer show`.

### Katalog kluczy i lokalizacje

`config/keys.json` to początkowa kopia 64 kluczy. Dane robocze zapisują się w KEY_CATALOG_FILE lub w keys.json obok DATA_FILE. `location_id` to ID miejsca UŻYCIA klucza (dodatni numer zapisany jako tekst). `description` jest jedynym polem opisu klucza. Dawne `use_description` jest dołączane do opisu przy odczycie katalogu (bez powielania identycznych wartości); następny zapis katalogu usuwa stare pole. `location` w timerze to tekst miejsca WYJĘCIA konkretnego przedmiotu, niezależny od katalogu. Nie znamy zweryfikowanych ID lokacji: wszystkie 64 są puste, linki pojawią się po ich uzupełnieniu. Nie wpisuj ID przykładowego ani ID miejsca zdobycia. Jedno ID miejsca użycia na klucz w tej wersji. W Mudlecie kliknięcie nazwy wywołuje `expandAlias("/idz ID")`; w WWW i Discordzie prowadzi do `https://delwing.github.io/arkadia-mapa/?loc=ID`. Katalog: `/bot timer keys` lub WWW → Katalog kluczy. Archiwum: `/bot timer archive` lub WWW → Archiwum.

## Architektura

```
WWW (HTML) ─────┐
Discord (HTTPS) ├── core.Router ── timer.Service ── timer.Store ── JSON
Mudlet (REST) ──┘                    │
                                      └── kolejne moduły niezależnie
```

- `cmd/arkadiabot` — konfiguracja, składanie modułów, HTTP, zakończenie procesu.
- `internal/core` — kontrakt modułu i router poleceń. `Request{Module, Command, Params, Actor}`.
- `internal/timer` — model, walidacja, obliczanie dat, interfejs repozytorium i implementacja plikowa.
- `internal/webui` — HTML wbudowany w binarkę i REST API.
- `internal/discord` — rejestracja poleceń, weryfikacja Ed25519, role, karty i formularze.
- `mudlet` — klient Lua i instrukcja aliasu.
- `deploy` — systemd i Caddy.

Nowy moduł implementuje `core.Module` (`Name`, `Execute`) i jest rejestrowany w `main`. API Mudleta automatycznie rozpoznaje zarejestrowany moduł; trzeba osobno dodać alias/obsługę prezentacji w Mudlecie, grupę slash commands i prezentację w Discordzie oraz widok WWW. Nie jest to system dynamicznych wtyczek. Warstwę magazynu można wymienić bez zmiany transportów.

## Reguły timera

- Klucz i magia są osobnymi typami (`key`, `magic`). Domyślnie oba mają 120 godzin od momentu wyjęcia, czyli 5 * 24 godzin rzeczywistych, także przy zmianie czasu letniego. Czas nie biegnie według czasu gry.
- `expires_at = taken_at + hours`. Lista zawiera tylko aktywne rekordy, sortowane rosnąco po `expires_at` (remisy po ID). Wygasłe, ręcznie usunięte i zrobione rekordy są przechowywane w archiwum przez `ARCHIVE_DAYS` od wygaśnięcia, usunięcia lub oznaczenia jako zrobione. Fizyczne czyszczenie następuje przy starcie i co minutę. Archiwum jest tylko do odczytu. `remaining_hours` to pozostały rzeczywisty czas w godzinach, `expires_local` to data w APP_TZ; `hours` pozostaje nominalną ważnością. Dodanie lub edycja z datą wygaśnięcia w przeszłości jest odrzucane.
- Jeśli data nie jest podana przy dodaniu, serwer przyjmuje bieżący czas. Format daty: RFC3339 (preferowany, dokładny offset) lub `2026-12-11 14:30` w `APP_TZ`. Daty w pliku zapisujemy w UTC. W niejednoznacznej godzinie zmiany czasu użyj RFC3339.
- Domyślne czasy konfiguruje `KEY_HOURS` i `MAGIC_HOURS`; wyjątki dla nazw magii w `MAGIC_OVERRIDES_JSON`, np. `{"przykładowy amulet":192}`. To wyłącznie przykładowa wartość, nie ustalenie mechaniki gry. Przy dodaniu ręczne `hours` ma pierwszeństwo. Zmiana konfiguracji nie zmienia wcześniejszych wpisów.
- Gildia właściciela to `APP_GUILD`. Brak sojuszników oznacza własny przedmiot; dowolna lista (do 15) oznacza wspólny. Powtórzenia i nazwa własnej gildii są usuwane z listy. Gildie są na razie tekstem, nie osobnymi kontami ani ACL.
- Lokalizacja jest opcjonalna. Każdy przedmiot ma osobne ID nawet przy identycznej nazwie, datę aktualizacji, twórcę i ostatniego edytora. WWW i przyciski Discorda używają wersji rekordu do ochrony przed nieaktualną edycją. Bezpośrednie komendy mogą podać wersję w API; inaczej ostatni zapis wygrywa.

## Katalog przedmiotów (nowość v0.2)

64 klucze z przekazanej tabeli, wraz z regionem, opisem i polem ID lokacji (puste tam, gdzie brak danych), są wbudowane w binarkę z `internal/catalog/keys.json`. Katalog magii pochodzi z `https://github.com/tjurczyk/arkadia-data/blob/master/magics_data.json` (format v2, mapa `magics`). Przed uruchomieniem wykonaj:

```sh
./scripts/import-magics.sh
# albo skopiuj plik z profilu Mudleta:
./scripts/import-magics.sh /ścieżka/do/magics_data_v2.json
```

Wymaga curl i python3 (tylko importer); domyślny plik `data/magics_data.json` można zmienić przez `MAGIC_CATALOG_FILE`. Po aktualizacji zrestartuj serwer. Brak pliku pozwala uruchomić serwer w trybie katalogu kluczy; nieznana magia zostanie odrzucona, a nie dodana bez weryfikacji. Pełnej bazy magii nie dołączono, ponieważ nie udało się pobrać pliku do środowiska budowania; importer pobiera ją na Twoim serwerze. Wyszukiwanie i rozpoznawanie nazw nie uwzględnia wielkości liter ani polskich znaków, wymaga pełnej nazwy przy dodawaniu. Odmiany z `regexps` nie są jeszcze używane do automatycznego wykrywania zdarzeń gry. Katalog jest źródłem walidacji, nie potwierdzeniem posiadania przedmiotu w grze.

## 1. Uruchomienie lokalne

Zainstaluj Go >=1.23 z repozytorium Ubuntu jeśli dostępny lub https://go.dev/dl/. Następnie w katalogu projektu:

```sh
cp .env.example .env
chmod 600 .env
# Wygeneruj dwa RÓŻNE sekrety, np. openssl rand -hex 32 (dwa razy).
# Wstaw do .env jako WEB_PASSWORD i API_TOKEN.
set -a; . ./.env; set +a
make build   # lub CGO_ENABLED=0 go build -o arkadiabot ./cmd/arkadiabot
./arkadiabot
```

WWW: http://127.0.0.1:8080/ (Basic Auth). Health: http://127.0.0.1:8080/healthz. Dostęp z innego komputera na etapie testu np. przez tunel SSH: `ssh -L 8080:127.0.0.1:8080 user@server`.

## 2. Discord

1. Utwórz aplikację na https://discord.com/developers/applications. Włącz instalację na serwerze (Guild Install), dodaj aplikację do swojego serwera z zakresami `bot` i `applications.commands`, zapewnij dostęp do kanału i możliwość wysyłania embedów. Nie potrzebujesz Message Content Intent.
2. Z General Information skopiuj Application ID i Public Key; z Bot skopiuj token. W Discordzie włącz Developer Mode, skopiuj ID serwera, ról uprawnionych do rejestru oraz opcjonalnie kanału. Ustaw odpowiednie `DISCORD_*` w `.env`. Token służy do rejestracji poleceń oraz publikacji i edycji wspólnej wiadomości.
3. Wystaw publiczny adres HTTPS poprzez reverse proxy (patrz wdrożenie). W Developer Portal ustaw Interactions Endpoint URL: `https://bot.example.org/discord/interactions`. Serwer musi już działać z poprawnym kluczem publicznym. Obsługuje PING i odrzuca błędne podpisy.
4. Zarejestruj komendę na swoim serwerze:

```sh
set -a; . ./.env; set +a
./arkadiabot register-discord
```

Użyj dedykowanej aplikacji; rejestracja aktualizuje istniejącą komendę `/bot` tej aplikacji. Inne nazwy komend pozostają bez zmian. Polecenia są typu slash, z polami wyboru Discorda (nie tekstowe wiadomości).

| Komenda | Parametry |
|---|---|
| `/bot timer add` | `name` (autocomplete), opcjonalnie `allies`, `taken_at`, `location` |
| `/bot timer check` | `name` (fragment nazwy) |
| `/bot timer list` | opcjonalnie `kind` (`key` lub `magic`) |
| `/bot timer show` | `id` |
| `/bot timer edit` | `id`, opcjonalnie `taken_at`, `hours`, `allies`, `location` |
| `/bot timer delete` | `id` |
| `/bot timer archive` | ostatnio wygasłe/usunięte |
| `/bot timer keys` | pełny katalog kluczy |

Lista Discorda ma po 5 pozycji na stronie, wybór rekordu do edycji z menu, przyciski nawigacji i odświeżania. Po zapisie formularza lista jest ponownie sortowana i aktualizowana. Długie nazwy są skracane w tabeli, a formularz zawiera pełną nazwę. Usuwanie przez `/bot timer delete id:…` lub przycisk na karcie `show`.

Przykład: `/bot timer add name:azurowy kościstobiały amulet allies:AL, OS`. Wpisujesz wartości do odpowiednich pól Discorda. Przyciski **Edytuj**, **Odśwież**, **Usuń** dostępne na karcie. W formularzu możesz też zmienić nazwę (na znaną w katalogu tego samego typu) i usunąć sojuszników przez wyczyszczenie pola. Przyciski modyfikują tylko rejestr, nie wysyłają komend do gry.

Gdy `DISCORD_BOARD_ENABLED=true`, wspólna lista i karty dodanych przedmiotów są publiczne w kanale rejestru. Gdy board jest wyłączony, `DISCORD_PUBLIC_CARDS=true` pozwala publikować karty w ustawionym kanale. Role i ID serwera kontrolują dostęp do komend i mutacji, niezależnie od kanału. Odczyt wszystkich danych nie jest rozdzielony per sojusznik.

## 3. Mudlet

W `Scripts` utwórz własny skrypt poza katalogiem `arkadia` i wklej `mudlet/arkadia_bot.lua`. Zmień URL oraz token (HTTPS i API_TOKEN). W `Aliases` utwórz alias poza katalogiem `arkadia`:

Regex:
```
^/bot\s+(\w+)\s+(\w+)(?:\s+(.*))?$
```
Kod:
```lua
ArkadiaBot.command(matches[2], matches[3], matches[4] or "")
```

Przykłady (dodawanie bez separatorów; przy edit nadal używamy `|`):

```
/bot timer add zloty klucz
/bot timer add KLUCZ zloty klucz AL,OS 2026-12-08 21:22
/bot timer add MAGIA azurowy koscistobialy amulet AL,OS
/bot timer check klucz
/bot timer list
/bot timer list magic
/bot timer archive
/bot timer keys
/bot timer add zloty klucz AL,OS | Brokilon - Rusalka
/bot timer show ID
/bot timer edit ID | 2026-12-08 21:22 | 120
/bot timer done ID
/bot timer delete ID
```

Przy `add`: opcjonalny typ KLUCZ/MAGIA, pełna nazwa, opcjonalne skróty gildii WIELKIMI LITERAMI po przecinku, opcjonalna data. Brak daty = czas serwera; sama data = 00:00 w APP_TZ. Jeśli brak gildii lub podano wyłącznie APP_GUILD, przedmiot jest własny. Godziny i lokalizację można zmienić przez edit. Miejsce wyjęcia można też podać przy add po separatorze `|`. Przy `edit`: ID | data | godziny | sojusznicy | lokalizacja; brak końcowego pola zachowuje wartość, podane puste pole sojuszników/lokalizacji usuwa ją. Użyj prawdziwego ID z listy.

Możesz wywołać z własnego triggera Lua po potwierdzonym wyjęciu:
```lua
ArkadiaBot.add("key", "nazwa klucza", nil, nil, "AL, OS", "lokalizacja")
```
Nie dostarczamy automatycznych triggerów gry, bo nie znamy rzeczywistych komunikatów o wyjęciu. Alias jest ręczny i nie wysyła tekstu do gry. Podlinkowany pakiet `tjurczyk/arkadia` przy aktualizacji nadpisuje własny katalog, dlatego rozszerzenie jest niezależne. Klient korzysta z `postHTTP` i `sysPostHttpDone`; nie był uruchamiany w prawdziwym Mudlecie w środowisku testowym.

## 4. REST API

`POST /api/v1/command`, JSON, `Authorization: Bearer API_TOKEN`. Wszystkie wartości `params` są łańcuchami tekstowymi. Odpowiedź to obiekt, tablica lub tekst potwierdzenia usunięcia. Błędy mają klucz `error` i status HTTP 400; uwierzytelnienie 401.

```sh
curl -sS http://127.0.0.1:8080/api/v1/command \
  -H "Authorization: Bearer $API_TOKEN" -H 'Content-Type: application/json' \
  -d '{"module":"timer","command":"add","params":{"name":"zloty klucz","allies":"AL, OS"}}'
curl -sS http://127.0.0.1:8080/api/v1/command \
  -H "Authorization: Bearer $API_TOKEN" -H 'Content-Type: application/json' \
  -d '{"module":"timer","command":"list","params":{"kind":""}}'
```

W `edit` parametry niewysłane zachowują poprzednią wartość. Opcjonalny `version` zapobiega nadpisaniu zmian. W `show` i `delete` wymagane ID. Nie umieszczaj tokenu w URL.

## 5. Wdrożenie Ubuntu / systemd

Po zbudowaniu binarki i skonfigurowaniu `.env`:

```sh
sudo useradd --system --user-group --home-dir /var/lib/arkadiabot --shell /usr/sbin/nologin arkadiabot
sudo install -d -m 755 /opt/arkadiabot
sudo install -m 755 arkadiabot /opt/arkadiabot/arkadiabot
sudo install -m 600 .env /etc/arkadiabot.env
sudoedit /etc/arkadiabot.env
# WAŻNE: zmień DATA_FILE=/var/lib/arkadiabot/timers.json
# MAGIC_CATALOG_FILE=/opt/arkadiabot/data/magics_data.json (skopiuj wcześniej zaimportowany plik)
# LISTEN_ADDR pozostaw 127.0.0.1:8080
sudo install -m 644 deploy/arkadiabot.service /etc/systemd/system/arkadiabot.service
sudo systemctl daemon-reload
sudo systemctl enable --now arkadiabot
sudo journalctl -u arkadiabot -f
```

Jeśli używasz publicznego Discorda/Mudleta, potrzebujesz poprawnego DNS, publicznie osiągalnego portu HTTPS 443, certyfikatu TLS i odpowiedniego firewall. Przykład Caddy (jeśli nie masz już własnego reverse proxy): zainstaluj Caddy, zmień domenę w `deploy/Caddyfile`, skopiuj konfigurację do `/etc/caddy/Caddyfile` **tylko na nowej instalacji** (na istniejącej dołącz blok bez nadpisywania pozostałych), sprawdź `sudo caddy validate --config /etc/caddy/Caddyfile`, przeładuj `sudo systemctl reload caddy`. Otwórz 80/443 zgodnie z polityką serwera. Nie wystawiaj portu 8080 bezpośrednio do internetu. Caddy przekazuje nagłówek Host, potrzebny w kontroli Origin dla formularzy WWW.

Zarejestruj komendy Discorda z terminala z ustawionymi zmiennymi środowiska; pozostaw token bota, jeśli board jest włączony. Zachowaj Public Key. Sekrety trzymaj poza repozytorium.

## 6. Dane, testy i ograniczenia MVP

`DATA_FILE` to atomowo zapisywany plik JSON (mutex, tymczasowy plik, fsync, rename). Nie uruchamiaj dwóch procesów na tym samym pliku. Backup: kopiuj plik danych do bezpiecznej lokalizacji; przy odtwarzaniu zatrzymaj usługę. Nie ma migracji SQL ani wieloinstancyjności. Po wzroście skali warto zaimplementować SQLite pod `timer.Store`. Nie ma pełnego audytu, logowania per użytkownik WWW/Mudlet, deduplikacji ponowionych żądań add ani limitów żądań; przed szerszym dostępem dodaj indywidualne tokeny, rate limiting, kontrolę powtórek i kopie zapasowe. Nie udostępniaj tokenu ani danych osobom spoza gildii. Brak rozdzielenia danych między sojusznikami. Brak automatycznych powiadomień, synchronizacji starych pojedynczych kart i mechaniki przenoszenia przedmiotu w grze.

```sh
make test
 go vet ./...
```

Testy sprawdzają cykl życia, 120 godzin przez DST, wyjątki magii, sojuszników, konflikt wersji, trwałość danych, WWW/API oraz symulowane podpisane interakcje Discorda (PING, role, add, formularz i zapis). Rzeczywista rejestracja na Discordzie, Caddy/systemd na docelowym Ubuntu oraz klient Mudlet wymagają osobnego testu integracyjnego.

Dokumentacja zewnętrzna: https://github.com/tjurczyk/arkadia · https://wiki.mudlet.org/w/Manual:Networking_Functions · https://docs.discord.com/developers/interactions/receiving-and-responding · https://docs.discord.com/developers/components/reference

### v0.5.1 — Region klucza

W formularzu WWW region jest listą wyboru: Ishtar lub Imperium. Pusta wartość oznacza region nieustalony. Istniejąca wartość historyczna (np. Imperium/Ishtar) może pozostać bez zmian, ale nie można przypisać jej nowemu rekordowi. Walidacja działa także po stronie Go. Nie ma migracji katalogu ani zmian w Discordzie lub Mudlecie.

## v0.6.1 – Dodawanie bezpośrednio ze wspólnej wiadomości Discord

Przycisk **Dodaj** jest widoczny na wszystkich stronach aktywnego rejestru (także gdy jest pusty). Nie pojawia się w archiwum. Kliknięcie otwiera formularz wyszukiwania po początku lub fragmencie nazwy klucza/magii, bez rozróżniania wielkości liter i polskich znaków. Puste pole pokazuje do 25 pierwszych dopasowań. Wyniki są prywatne (ephemeral), z listą maksymalnie 25 pozycji i przyciskiem „Szukaj ponownie”. Początki nazw są preferowane; przy większej liczbie wyników trzeba zawęzić zapytanie. Discord nie udostępnia dynamicznego autocomplete dla tekstowego pola modalnego; istniejące `/bot timer add name:` zachowuje autocomplete podczas pisania.

Po wybraniu pozycji otwiera się formularz zawierający nazwę wybranego przedmiotu i cztery opcjonalne pola: data wyjęcia (puste = aktualna), ważność w godzinach (puste = konfiguracja, także indywidualne wyjątki magii), sojusznicy (puste = tylko nasz), lokalizacja wyjęcia. Zapis korzysta z istniejącego Timer Service i aktualizuje prywatną wiadomość z wynikami. Od v0.10.11 na kanale pojawia się publiczna karta i pod nią odświeżony rejestr. Każdy etap podlega autoryzacji serwera i roli. Katalog kluczy nadal można edytować tylko przez WWW. Katalog magii musi być już zaimportowany.

Aktualizacja z v0.6 wymaga wyłącznie przebudowania i restartu Go. Nie wymaga zmian `.env`, migracji danych, ponownej rejestracji slash commands ani podmiany Mudleta. Zachować plik stanu wiadomości Discord i pliki danych. Testy obejmują symulowane interakcje oraz istniejący mechanizm synchronizacji rejestru; test na żywym Discordzie pozostaje do wykonania.

## v0.6.2 – Jednoznaczny wynik wyszukiwania

Jeśli katalog zwraca dokładnie jeden wynik (klucz lub magię), bot pokazuje nazwę i przycisk **Dodaj**, który otwiera istniejący formularz szczegółów bez wyboru z listy. Przy wielu wynikach nadal wyświetla listę; przy braku wyników pozostaje możliwość ponownego wyszukiwania. Discord nie zezwala na otwarcie kolejnego modala bezpośrednio z MODAL_SUBMIT (https://docs.discord.com/developers/interactions/receiving-and-responding), dlatego potrzebne jest jedno kliknięcie. Nie następuje automatyczny zapis przedmiotu. Autoryzacja i prywatność pozostają bez zmian. Aktualizacja wymaga tylko przebudowania i restartu Go; bez zmian konfiguracji, danych, Mudleta i rejestracji komend.


## v0.6.3 – Komendy na całym serwerze, publikacja na dedykowanych kanałach

`DISCORD_GUILD_ID` i `DISCORD_ROLE_IDS` kontrolują dostęp do `/bot` (w tym autocomplete, przyciski i formularze). Wystarczy jedna z podanych ról. Komendy działają na dowolnym kanale tego serwera, o ile Discord pozwala tam używać komend aplikacji. Inne serwery i DM pozostają niedozwolone. `DISCORD_CHANNEL_ID` określa wyłącznie kanał wspólnego rejestru; `DISCORD_REMINDER_CHANNEL_ID` nadal określa kanał alarmów.

Przy `DISCORD_BOARD_ENABLED=true` komenda `/bot timer list` zwraca prywatny link do bieżącego rejestru. Od v0.10.11 dodanie przedmiotu publikuje kartę na kanale jego rejestru. Alarmy pozostają na dedykowanym kanale. Publiczna nawigacja wspólnego rejestru nadal jest dostępna dla osób widzących tę konkretną wiadomość; modyfikacje wymagają roli. W trybie starszych kart (board wyłączony, `DISCORD_PUBLIC_CARDS=true`) publiczne karty mogą pojawiać się tylko na `DISCORD_CHANNEL_ID`, poza nim odpowiedzi są prywatne. Nie tworzymy dodatkowych publicznych kart na innych kanałach.

Nie zmieniono struktury komend ani formatu konfiguracji. Wystarczy przebudować i zrestartować aplikację. W razie braku komendy na danym kanale sprawdź ustawienia Discorda: Server Settings → Integrations → Arkadia Bot oraz uprawnienie Use Application Commands na kanale.

## v0.7.1 — version and radar diagnostics

- `./arkadiabot --version` (no .env required), `GET /version` (plain text), `GET /healthz` (unchanged `ok`, plus `X-Arkadia-Version` header), WWW and radar page, startup journal and `/bot info version` (Discord and Mudlet). Git builds include short revision and `.dirty` when Go reports local changes. Mudlet also prints its own script version.
- Startup logs now explicitly report whether radar is enabled and, if enabled, room/area/player counts. `RADAR_ENABLED=true` must be set in the actual service environment. Invalid bool or invalid map/credentials still prevent startup. Disabled radar returns 503 rather than 404. Both `/radar` and `/radar/` are supported.
- Check `curl -i http://127.0.0.1:8070/radar` (adjust port): 401 means enabled/authentication required, 503 disabled, 404 old build or wrong routing. Then `curl -u radar http://127.0.0.1:8070/api/v1/map/status` (curl prompts for password). Verify public proxy routes `/radar`, `/radar/*`, `/api/v1/map/*`, `/version` and forwards Authorization. A 200 with no players is normal until someone opts in. Do not expose player positions publicly.
- For an existing checkout-based systemd service, `bash scripts/deploy.sh` updates with fast-forward only, tests and builds a temporary binary and registers Discord commands before stopping the service. It atomically replaces the executable in that checkout, starts the service and prints status/logs. It assumes your trusted `.env` is Bash-compatible and that `ExecStart` points to this checkout. It deliberately does not overwrite your existing run.sh, configuration or data. No automatic rollback on failed service startup.
- Re-register Discord commands once to expose `/bot info version`; replace `mudlet/arkadia_bot.lua`, preserving your configured URL/token. No change required to `arkadia_radar.lua` or existing data files.


## v0.7.3 — oryginalny DAT i renderer Delwinga (bez npm)

### Instalacja na Ubuntu

```bash
cd /home/discord/arkadia-bot
# po zastosowaniu patcha, jako właściciel checkoutu:
bash scripts/install-radar-renderer.sh
```

Instalator pobiera gotowe, przypięte wersje pakietów przez HTTPS i rozpakowuje je do `vendor/radar/`. Nie instaluje npm, Node.js ani nie uruchamia skryptów pakietów. Wymaga curl, tar i zwykłych narzędzi systemowych. Zależności: `mudlet-map-renderer@3.3.0`, `mudlet-map-binary-reader@2.0.0`, `konva@10.2.4`, `qtdatastream-web@0.0.1`. Są to gotowe moduły ES, instalowane lokalnie i serwowane z tego samego hosta. Zachowaj katalog vendor; nie jest częścią ZIP/Git i usługa musi mieć do niego dostęp do odczytu. Nie uruchamiaj instalatora przez sudo. Aktualizacja mapy nie aktualizuje kodu JavaScript. Upstream renderer i reader są na licencji MIT, zachowujemy metadane/teksty licencji zawarte w oryginalnych paczkach. Instalator nie aktualizuje istniejącego katalogu bez decyzji administratora. Nie zweryfikowano rzeczywistych paczek w środowisku budowania, ponieważ brak dostępu sieciowego; przed produkcyjnym udostępnieniem sprawdź w przeglądarce.

Opcje `.env`:

```ini
RADAR_ENABLED=true
RADAR_MAP_FILE=data/map_master3.dat
RADAR_MAP_AUTO_UPDATE=true
# RADAR_VENDOR_DIR=vendor/radar
```

Zachowaj dotychczasowe hasła, tokeny i pliki danych. Dawny `RADAR_MAP_FILE=data/radar-map.json` jest automatycznie interpretowany jako `data/map_master3.dat` (stary JSON pozostaje na dysku). `RADAR_MAP_CONVERTER` jest ignorowany, usuń opcjonalnie tę zmienną. Serwer nie uruchamia żadnego programu konwertującego. Katalog nadrzędny mapy musi być zapisywalny przez usługę; przy checkout `/home/discord/arkadia-bot` i `ReadWritePaths=/home/discord/arkadia-bot/data` nie trzeba zmieniać systemd.

```bash
go test ./...
go vet ./...
make build OUTPUT=arkadiabot.new
sudo systemctl stop arkadiabot
mv -f arkadiabot.new arkadiabot
sudo systemctl start arkadiabot
sudo journalctl -u arkadiabot -n 30 --no-pager
curl -u radar http://127.0.0.1:8070/api/v1/map/status
```

Możesz też użyć `scripts/deploy.sh` po opublikowaniu zmian. Nie trzeba aktualizować Mudleta ani rejestrować komend Discorda.

### Dane i aktualizacje

Serwer pobiera mapę z GitHub Releases (publiczny API, bez tokenu) przy starcie i na żądanie administratora w `/radar/admin`. `RADAR_MAP_AUTO_UPDATE=false` wyłącza sprawdzanie przy starcie. Porównuje tag, ID i digest assetu. Oryginalny plik zapisuje jako `map_master3.dat.<sha256>.dat` i atomowo aktualizuje `map_master3.dat.meta.json`. Poprzednie pliki pozostają na dysku (można sprzątać starsze wersje, nie usuwając pliku wskazanego przez manifest). Weryfikuje rozmiar, dostępny digest GitHub i nagłówek wersji DAT (16–20); przy restarcie sprawdza hash cache. Nie parsuje całej mapy w Go. Przeglądarka dekoduje mapę w RAM. Błąd pobierania nie nadpisuje manifestu. Błąd dekodowania nowej mapy pozostawia poprzedni widok w już otwartej przeglądarce, ale nowa sesja wymaga poprawnej mapy; brak pełnego automatycznego rollbacku po błędzie dekodera. Po aktualizacji otwarta strona pobiera nowe dane, zachowując obszar w miarę możliwości. W razie błędu przejrzyj konsolę przeglądarki i journal.

Radar ma własny panel uczestników i kontrolki strefy, poziomu, wyszukiwania po ID, zoomu oraz śledzenia. Zgodnie z API Delwinga używa `MapReader` oraz `SceneOverlay` do wspólnego znacznika i nazw uczestników na tej samej lokacji. Nie ma wszystkich narzędzi pełnego interfejsu mapy Delwinga (np. minimapki i edytora tras). Pozycje są nadal w RAM, nie opuszczają serwera. Ponieważ serwer nie parsuje DAT, akceptuje dodatnie ID lokacji od uprawnionego klienta; nieznane ID jest oznaczone na liście jako poza mapą i nie jest rysowane. Stare endpointy `/api/v1/map/areas` i `/api/v1/map/rooms` zastąpiono lokalnym odczytem w przeglądarce. API Mudleta (`/api/v1/map/position`) nie zmienia się.

### Diagnostyka

- `GET /api/v1/map/status` pokazuje `ready`, źródłowy tag, SHA-256, rozmiar i wynik aktualizacji; liczba lokacji/stref wyświetlana jest po dekodowaniu w WWW.
- `GET /radar/map_master3.dat` wymaga Basic Auth. Odpowiedź 503 oznacza brak cache, 409 przy parametrze `sha` oznacza zmianę wersji.
- `/radar/vendor/…` udostępnia wyłącznie lokalne pliki JS/MJS po autoryzacji; proxy musi przekazywać `/radar/*` i `/api/v1/map/*`, w tym Authorization. CSP blokuje połączenia do zewnętrznych hostów; dopuszcza lokalne moduły, osadzone obrazy mapy i style renderera.
- `POST /radar/admin/update` wymaga konta administratora i nagłówka `X-Arkadia-Map-Update: 1`.
- `GET /version` pokaże v0.7.3. Biblioteki, rzeczywisty DAT i wizualizacja w przeglądarce wymagają testu na Ubuntu. Testy Go symulują GitHub API i sprawdzają cache, autoryzację, zachowanie pozycji i obsługę zmian. Nie deklarujemy potwierdzonego renderowania rzeczywistej mapy.

Źródła API: https://github.com/Delwing/mudlet-map-renderer oraz https://github.com/Delwing/node-mudlet-map-binary-reader.


## v0.8.2 — jeden opis klucza

Katalog WWW i Mudlet mają tylko pole Opis. Publiczny rejestr kluczy Discord wyświetla opis katalogowy bezpośrednio pod nazwą; jeśli go nie ma, pokazuje czerwony symbol i komunikat o uzupełnieniu katalogu. Magia pozostaje bez zmian. Zmiana opisu aktualizuje istniejącą wiadomość przez Board Worker. Dłuższe opisy mogą zmniejszyć liczbę pozycji na stronie, aby zachować limit Discord. Nie nadpisuj roboczego `keys.json` przy wdrożeniu. Starszy pakiet Mudleta nadal obsłuży timery; aktualny pakiet usuwa zbędną kolumnę z katalogu.

## Dystrybucja Mudlet — GitHub Actions (wariant B)

> Od v0.9.7 publikator wysyła tylko źródła Lua i generator; poniższy opis dotyczy historycznego wariantu B (do v0.9.6).

Uruchom jako właściciel checkoutu `./scripts/publish-mudlet.sh` (Git, Python 3, sha256sum, flock). Wersja pochodzi z `ArkadiaBot.version` w `mudlet/arkadia_bot.lua`. Przed kolejną publikacją podnieś wersję. Skrypt klonuje/aktualizuje sąsiednie repo `arkadia-bot-mudlet`, buduje paczkę, kopiuje `ArkadiaBot.mpackage`, `VERSION`, `SHA256SUMS` i zarządzany workflow `.github/workflows/release.yml`, tworzy commit i tag `vX.Y.Z`, po czym wysyła oba atomowo. Workflow tworzy GitHub Release z trzema załącznikami. Na Ubuntu nie potrzeba `gh` ani osobnego tokenu API.

Domyślnie origin to `git@github.com:Arkadia-RPG-MUD/arkadia-bot-mudlet.git`, branch `master`. Można użyć `MUDLET_REMOTE`, `MUDLET_RELEASE_DIR` i `MUDLET_BRANCH` (np. `main`, jeśli takie repo już istnieje). Upewnij się, że używana tożsamość Git ma prawo zapisu gałęzi, tagów i workflow, a GitHub Actions jest włączone. Jeśli wypychasz z innego workflow, zwykły `GITHUB_TOKEN` nie uruchomi workflow publikacji; potrzebne są właściwe poświadczenia GitHub App lub PAT. Nie uruchamiaj przez sudo. Skrypt odmawia nadpisania istniejącego tagu lub lokalnych zmian. Po nieudanym push sprawdź stan lokalnego commita i tagu przed ponowną próbą; nie usuwaj opublikowanych tagów.

Sprawdź zakładki Actions i Releases w repozytorium dystrybucyjnym. Niepowodzenie joba można ponowić w Actions bez zmiany wersji. Workflow nie nadpisuje już opublikowanych wydań, a niedokończony draft może wznowić. Nie ustawia `--latest` na siłę, pozostawiając wybór GitHubowi. Publiczne repo jest potrzebne, aby przyszły klient pobierał pakiety bez GitHub credentials. Stała ścieżka: `https://github.com/Arkadia-RPG-MUD/arkadia-bot-mudlet/releases/latest/download/ArkadiaBot.mpackage`. Ten etap nie implementuje automatycznego updatera w Mudlecie i nie zmienia działania backendu Go.
