# Arkadia Bot — framework gildii v0.7.2

Samodzielny serwer Go 1.23+, Linux/Ubuntu. Jeden proces obsługuje WWW, Discord i Mudlet. Bez zależności Go spoza standardowej biblioteki i bez osobnej usługi bazy danych. Automatyczna konwersja mapy Delwinga wymaga Node.js 20+ (uruchamiany tylko podczas aktualizacji mapy).

## v0.7.0 — radar (moduł Mapa)

Radar działa w tym samym procesie Go, ale ma niezależne endpointy i uprawnienia. Domyślnie wyłączony. Udostępniane są wyłącznie bieżące lokacje postaci uczestników; nie ma historii ruchu, żadnych danych GPS ani publikacji pozycji na Discordzie. Dane pozycji są w RAM, przeterminowane znikają z listy po TTL, restart zeruje listę. Każdy gracz musi świadomie włączyć radar po zalogowaniu do gry.

### 1. Mapa

Od v0.7.2 nie trzeba eksportować mapy ręcznie. Serwer sprawdza najnowszy stabilny Release repozytorium https://github.com/Delwing/arkadia-mapa i pobiera plik `map_master3.dat` przypisany do tego wydania. Szczegóły instalacji konwertera i aktualizacji w sekcji poniżej. Istniejący `radar-map.json` pozostaje używany do momentu udanej aktualizacji. Eksporter `mudlet/export_radar_map.lua` pozostaje opcjonalnym sposobem awaryjnym. Nie zastępuj działającej mapy bez kopii; wszyscy uczestnicy powinni używać zgodnej wersji mapy.

Radar renderuje własną, uproszczoną mapę SVG (strefa i poziom z). Nie używa iframe publicznej mapy i nie wysyła do niej pozycji. Klikalny link do Delwinga otwiera wybrane ID, czyli przekazuje je zewnętrznej stronie dopiero przy świadomym kliknięciu. Brakujące ID na serwerze odrzucane są kodem 422 i stary znacznik znika. Nie ma jeszcze pełnej oprawy graficznej ani wszystkich specjalnych wyjść mapy Delwinga.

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
RADAR_MAP_FILE=data/radar-map.json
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

Mapa pokazuje wszystkich aktywnych uczestników w wybranej strefie i na wybranym poziomie; panel boczny pokazuje także osoby w pozostałych strefach. Kliknięcie gracza przełącza strefę/poziom, opcjonalne śledzenie centruje mapę po jego ruchu. Gracze w jednej lokacji mają wspólny znacznik z nazwami. Aktualizacja co 2 s przez HTTP (bez WebSocket). Można zmieniać skalę, przesuwać mapę i kliknąć ID, aby otworzyć mapę Delwinga. Brak połączenia z API usuwa wyświetlane pozycje.

Endpointy: `POST /api/v1/map/position` z Bearer tokenem uczestnika, JSON `{"active":true,"room_id":123,"seq":1700000000000}` (seq to bieżące milisekundy Unix, monotoniczne w ramach klienta), `active:false` wyłącza pozycję. `GET /api/v1/map/players`, `/areas`, `/rooms?area=1&z=0` pod tym samym prefiksem wymagają Basic Auth radaru lub administratora. Aktualizacje nie przechodzą przez ogólny router timerów, żeby wspólny API_TOKEN nie umożliwiał podszywania się pod uczestników. Wersja MVP nie wprowadza komend Discorda dla mapy. Należy potwierdzić zgodność udostępniania pozycji z zasadami gry przed użyciem przez gildię.

Źródła techniczne: https://github.com/Delwing/arkadia-mapa, https://github.com/Delwing/mudlet-map-renderer, https://wiki.mudlet.org/w/Manual:Mapper_Functions, https://wiki.mudlet.org/w/Manual:Networking_Functions. Kod radaru jest własny, nie dołączono obcych map ani bibliotek. Testy Go i mock Mudleta nie zastępują testu z rzeczywistą mapą i klientem.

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

### Jedna wiadomość na Discordzie

Worker Go publikuje jedną wiadomość na skonfigurowanym kanale, zapisuje jej ID na dysku i edytuje ją przez Discord REST API: `PATCH /channels/{channel}/messages/{message}`. Sprawdza zmiany aktywnych rekordów co 5 sekund i przelicza pozostałe godziny co godzinę, również po restarcie. Jeśli wiadomość została usunięta (Discord 10008), odtworzy ją przy najbliższej aktualizacji. Zachowuj plik stanu razem z bazą. Utrata pliku stanu może spowodować nową wiadomość; stary rejestr trzeba wtedy usunąć ręcznie. Przy zmianie kanału usuń starą wiadomość i przenieś plik stanu przed restartem. Nie uruchamiaj dwóch instancji. Możesz przypiąć wiadomość ręcznie. Nie potrzebujesz Gateway ani uprawnień Administrator. Wymagane: View Channel, Send Messages, Embed Links, Read Message History; użytkownicy widzą tabelę zgodnie z uprawnieniami kanału. Nawigacja aktywnej tabeli dostępna dla wszystkich widzących kanał, zmiany tylko dla ról `DISCORD_ROLE_IDS`. Lista dzieli się na 5 rekordów na stronę (jedna wiadomość, wspólna strona); aktualizacja automatyczna wraca do pierwszej strony. Discord nie ma tabel Markdown z klikalnymi nazwami, dlatego w embedzie każdy rekord ma czytelny blok z nazwą, czasem, danymi współdzielenia, lokalizacją i ID. Nazwy pozostają klikalne po ustawieniu ID lokacji. Długie pola są skracane, szczegóły pozostają w show/edit. Polecenie list odsyła do wspólnej wiadomości, filtrowane listy i pozostałe odpowiedzi są prywatne. Usuń stare publiczne karty ręcznie.

### Katalog kluczy i lokalizacje

`config/keys.json` to początkowa kopia 64 kluczy. Dane robocze zapisują się w KEY_CATALOG_FILE lub w keys.json obok DATA_FILE. `location_id` to ID miejsca UŻYCIA klucza (dodatni numer zapisany jako tekst). `use_description` opisuje przeznaczenie klucza; `description` zachowuje opis z przesłanej tabeli. `location` w timerze to tekst miejsca WYJĘCIA konkretnego przedmiotu, niezależny od katalogu. Nie znamy zweryfikowanych ID lokacji: wszystkie 64 są puste, linki pojawią się po ich uzupełnieniu. Nie wpisuj ID przykładowego ani ID miejsca zdobycia. Jedno ID miejsca użycia na klucz w tej wersji. W Mudlecie kliknięcie nazwy wywołuje `expandAlias("/idz ID")`; w WWW i Discordzie prowadzi do `https://delwing.github.io/arkadia-mapa/?loc=ID`. Katalog: `/bot timer keys` lub WWW → Katalog kluczy. Archiwum: `/bot timer archive` lub WWW → Archiwum.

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
- `expires_at = taken_at + hours`. Lista zawiera tylko aktywne rekordy, sortowane rosnąco po `expires_at` (remisy po ID). Wygasłe i ręcznie usunięte rekordy są niewidoczne w aktywnej liście i przechowywane przez ARCHIVE_DAYS (od wygaśnięcia lub usunięcia); fizyczne czyszczenie następuje przy starcie i co minutę. Archiwum jest tylko do odczytu. `remaining_hours` to pozostały rzeczywisty czas w godzinach, `expires_local` to data w APP_TZ; `hours` pozostaje nominalną ważnością. Dodanie lub edycja z datą wygaśnięcia w przeszłości jest odrzucane.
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

Gdy `DISCORD_BOARD_ENABLED=true`, jedna wspólna lista jest publiczna w kanale, a pozostałe odpowiedzi prywatne. Gdy board jest wyłączony, `DISCORD_PUBLIC_CARDS=true` pozwala publikować karty w ustawionym kanale. Role i ID serwera kontrolują dostęp do komend i mutacji, niezależnie od kanału. Odczyt wszystkich danych nie jest rozdzielony per sojusznik.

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

Po wybraniu pozycji otwiera się formularz zawierający nazwę wybranego przedmiotu i cztery opcjonalne pola: data wyjęcia (puste = aktualna), ważność w godzinach (puste = konfiguracja, także indywidualne wyjątki magii), sojusznicy (puste = tylko nasz), lokalizacja wyjęcia. Zapis korzysta z istniejącego Timer Service i aktualizuje prywatną wiadomość z wynikami. Publiczny rejestr aktualizuje dotychczasowy Board Worker, bez tworzenia kolejnej tabeli. Każdy etap podlega autoryzacji serwera i roli. Katalog kluczy nadal można edytować tylko przez WWW. Katalog magii musi być już zaimportowany.

Aktualizacja z v0.6 wymaga wyłącznie przebudowania i restartu Go. Nie wymaga zmian `.env`, migracji danych, ponownej rejestracji slash commands ani podmiany Mudleta. Zachować plik stanu wiadomości Discord i pliki danych. Testy obejmują symulowane interakcje oraz istniejący mechanizm synchronizacji rejestru; test na żywym Discordzie pozostaje do wykonania.

## v0.6.2 – Jednoznaczny wynik wyszukiwania

Jeśli katalog zwraca dokładnie jeden wynik (klucz lub magię), bot pokazuje nazwę i przycisk **Dodaj**, który otwiera istniejący formularz szczegółów bez wyboru z listy. Przy wielu wynikach nadal wyświetla listę; przy braku wyników pozostaje możliwość ponownego wyszukiwania. Discord nie zezwala na otwarcie kolejnego modala bezpośrednio z MODAL_SUBMIT (https://docs.discord.com/developers/interactions/receiving-and-responding), dlatego potrzebne jest jedno kliknięcie. Nie następuje automatyczny zapis przedmiotu. Autoryzacja i prywatność pozostają bez zmian. Aktualizacja wymaga tylko przebudowania i restartu Go; bez zmian konfiguracji, danych, Mudleta i rejestracji komend.


## v0.6.3 – Komendy na całym serwerze, publikacja na dedykowanych kanałach

`DISCORD_GUILD_ID` i `DISCORD_ROLE_IDS` kontrolują dostęp do `/bot` (w tym autocomplete, przyciski i formularze). Wystarczy jedna z podanych ról. Komendy działają na dowolnym kanale tego serwera, o ile Discord pozwala tam używać komend aplikacji. Inne serwery i DM pozostają niedozwolone. `DISCORD_CHANNEL_ID` określa wyłącznie kanał wspólnego rejestru; `DISCORD_REMINDER_CHANNEL_ID` nadal określa kanał alarmów.

Przy `DISCORD_BOARD_ENABLED=true` odpowiedzi na komendy są prywatne (ephemeral), `/bot timer list` zwraca link do wspólnego rejestru, a Board Worker aktualizuje jedną istniejącą publiczną wiadomość. Alarmy pozostają na dedykowanym kanale. Publiczna nawigacja wspólnego rejestru nadal jest dostępna dla osób widzących tę konkretną wiadomość; modyfikacje wymagają roli. W trybie starszych kart (board wyłączony, `DISCORD_PUBLIC_CARDS=true`) publiczne karty mogą pojawiać się tylko na `DISCORD_CHANNEL_ID`, poza nim odpowiedzi są prywatne. Nie tworzymy dodatkowych publicznych kart na innych kanałach.

Nie zmieniono struktury komend ani formatu konfiguracji. Wystarczy przebudować i zrestartować aplikację. W razie braku komendy na danym kanale sprawdź ustawienia Discorda: Server Settings → Integrations → Arkadia Bot oraz uprawnienie Use Application Commands na kanale.

## v0.7.1 — version and radar diagnostics

- `./arkadiabot --version` (no .env required), `GET /version` (plain text), `GET /healthz` (unchanged `ok`, plus `X-Arkadia-Version` header), WWW and radar page, startup journal and `/bot info version` (Discord and Mudlet). Git builds include short revision and `.dirty` when Go reports local changes. Mudlet also prints its own script version.
- Startup logs now explicitly report whether radar is enabled and, if enabled, room/area/player counts. `RADAR_ENABLED=true` must be set in the actual service environment. Invalid bool or invalid map/credentials still prevent startup. Disabled radar returns 503 rather than 404. Both `/radar` and `/radar/` are supported.
- Check `curl -i http://127.0.0.1:8070/radar` (adjust port): 401 means enabled/authentication required, 503 disabled, 404 old build or wrong routing. Then `curl -u radar http://127.0.0.1:8070/api/v1/map/areas` (curl prompts for password). Verify public proxy routes `/radar`, `/radar/*`, `/api/v1/map/*`, `/version` and forwards Authorization. A 200 with no players is normal until someone opts in. Do not expose player positions publicly.
- For an existing checkout-based systemd service, `bash scripts/deploy.sh` updates with fast-forward only, tests and builds a temporary binary and registers Discord commands before stopping the service. It atomically replaces the executable in that checkout, starts the service and prints status/logs. It assumes your trusted `.env` is Bash-compatible and that `ExecStart` points to this checkout. It deliberately does not overwrite your existing run.sh, configuration or data. No automatic rollback on failed service startup.
- Re-register Discord commands once to expose `/bot info version`; replace `mudlet/arkadia_bot.lua`, preserving your configured URL/token. No change required to `arkadia_radar.lua` or existing data files.


## v0.7.2 — automatyczna aktualizacja mapy Delwinga

**Jednorazowa instalacja na Ubuntu**, w katalogu repozytorium (jako właściciel checkoutu, bez sudo dla npm):

```bash
node --version  # Node.js >= 20, dostępny dla użytkownika usługi systemd
npm --version
npm --prefix scripts/map-converter install --omit=dev --ignore-scripts
```

Konwerter używa `mudlet-map-binary-reader@2.0.0` z https://github.com/Delwing/node-mudlet-map-binary-reader. Pakiet nie jest dołączony do ZIP. `npm install` tworzy lokalny lockfile; zachowaj go i w przyszłości używaj `npm ci --prefix scripts/map-converter --omit=dev --ignore-scripts`. Nie uruchamiamy npm w procesie usługi. Go nadal kompiluje się bez dodatkowych bibliotek. Node musi znajdować się w PATH usługi (instalacja w nvm dostępna wyłącznie w interaktywnym shellu nie wystarczy).

Opcje `.env`:

```ini
RADAR_ENABLED=true
RADAR_MAP_FILE=data/radar-map.json
RADAR_MAP_AUTO_UPDATE=true
# RADAR_MAP_CONVERTER=scripts/map-converter/convert.mjs
```

Domyślnie aktualizacja przy starcie jest włączona (także bez ustawienia `RADAR_MAP_AUTO_UPDATE`). `false` wyłącza sprawdzanie przy starcie, ale nadal pozwala na ręczne odświeżenie. Ścieżki względne odnoszą się do `WorkingDirectory` usługi. Katalog nadrzędny `RADAR_MAP_FILE` musi pozwalać na tworzenie katalogu tymczasowego i atomowy rename (np. `ReadWritePaths=/home/discord/arkadia-bot/data`). Zachowaj istniejące `radar-players.json`, hasła i inne ustawienia. W razie braku cache radar startuje pusty i informuje o braku mapy; timery/Discord działają niezależnie.

Uruchom `go test -race ./...`, `go vet ./...`, `make build`, restart usługi. Nie trzeba zmieniać Mudleta ani rejestrować komend Discord. W `/radar` wyświetla się wersja mapy, liczba lokacji/stref i status aktualizacji. Administrator WWW (`WEB_USER`/`WEB_PASSWORD`) może użyć **Sprawdź i aktualizuj mapę**, dostępnego również przez `/radar/admin`. Zwykły użytkownik radaru może odczytywać status, lecz nie uruchamia aktualizacji. Przy współdzielonym logowaniu HTTP Basic przeglądarka może wymagać ponownego logowania kontem administratora (w razie potrzeby otwórz osobne okno prywatne).

Serwer odczytuje `GET https://api.github.com/repos/Delwing/arkadia-mapa/releases/latest`, sprawdza tag i ID assetu, pobiera `https://github.com/Delwing/arkadia-mapa/releases/download/<tag>/map_master3.dat` wyłącznie gdy wersja/asset się zmieniły. Waliduje długość i SHA-256, jeśli GitHub zwraca digest. Konwerter przekształca dane binarne do uproszczonego modelu radaru. Po walidacji zapisuje `radar-map.json` atomowo razem z metadanymi `source`, wymienia mapę w RAM i przelicza strefy/poziomy aktywnych uczestników. Przeglądarka pobiera nową mapę bez restartu usługi. Pozycje nie są wysyłane do GitHuba. Plik `.dat` jest tymczasowy i nie jest przechowywany po konwersji. W razie błędu sieci, limitu API, nieobsługiwanej wersji pliku lub błędu zapisu poprzednia mapa pozostaje bez zmian; szczegóły w `journalctl -u arkadiabot`. Nie pobieramy kodu ani zależności podczas aktualizacji mapy. Jedna aktualizacja naraz, limit czasu 4 minuty.

API: `GET /api/v1/map/status` (odczyt radaru lub administrator), `POST /radar/admin/update` (wyłącznie administrator, nagłówek `X-Arkadia-Map-Update: 1`, odpowiedź 202, status przez polling). Proxy powinien przekazywać `/radar`, `/radar/*`, `/api/v1/map/*`, Basic Auth i nagłówek aktualizacji. Nie wystawiać Go bezpośrednio bez HTTPS.

Ograniczenia testów: w środowisku budowania nie można było pobrać pliku Delwinga ani paczki npm. Testy adaptera używają przykładowego modelu opisanego w dokumentacji biblioteki; testy Go symulują GitHub API i konwerter, w tym zachowanie cache, restart, aktualizację położenia oraz uprawnienia. Pierwszą konwersję rzeczywistej mapy należy sprawdzić w Ubuntu. Renderer pozostaje dotychczasowym schematycznym SVG, a nie pełnym rendererem Delwinga. Numery wersji skryptów Lua pozostają bez zmian, ponieważ nie wymagają aktualizacji.
