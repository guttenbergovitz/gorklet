# Gorklet: plan parity z murklet v0.10.0

> Śledzenie: decyzje w `docs/adr/` (ADR 0001–0006), zadania w beads (`bd list`, prefiks `gork`). Ten plik opisuje kolejność i stan; beads jest źródłem prawdy dla otwartej pracy.

## Status

**0.1 zrobione** (testy: 13 zielonych, `-race` czysty, smoke test binarki przez HTTP):
- `/healthz`, `GET /load` (w, h, q, f, filter, auto-filtr), `POST /cache/cleanup` z tokenem (constant-time), `url` per-source purge zwraca 501.
- Formaty wyjściowe: jpeg, png, gif, **webp** (`go-webp/v2`), **avif** (`gav1d/avif`). Wejście: jpeg, png, gif, webp, avif.
- Origin `local` z walidacją ścieżki, symlink containment, sprawdzeniem pliku na uchwycie, limitem rozmiaru.
- Cache FS: klucz BLAKE3 z długością pól, sharding 2 znaki, zapis przez rename, cleanup.
- `sig` HMAC-SHA256 (kanoniczna kolejność parametrów), `gorklet sign`.
- `Accept` negotiation (AVIF > WebP > JPEG > PNG), `Vary: Accept` tylko przy negocjacji.
- ETag (strong) i 304, singleflight po kluczu wariantu, guard pikseli (50 MP) przed dekodowaniem.

**0.2 — pomiar AVIF (gav1d vs rav1e w murklet):**
- Zdjęcia (5 próbek, q 30/50/75/90), wynik w `tools/avifcmp`. Jakość liczona PSNR po dekodowaniu tym samym dekoderem (gav1d).
- Dla zdjęć JPEG krzywe rozmiar–PSNR są zbliżone. Przy zbliżonym rozmiarze różnica w PSNR to ok. ±1–2 dB w obie strony, bez wyraźnego zwycięzcy. Gorklet nieco lepszy na małych plikach, murklet nieco lepszy na dużym leather.
- Czas kodowania w serwerze: gorklet 0,15–1,8 s, murklet 0,5–10,9 s (3–7× szybciej). Pomiar pojedynczy, bez kontroli obciążenia.
- **Anomalia `alchemy.png` (RGBA) wyjaśniona:** 15–16 dB było artefaktem komparatora (RGB pod pikselami przezroczystymi). Po liczeniu tylko na pikselach nieprzezroczystych (`-opaque`): murklet q50 180 kB / 28,2 dB, gorklet q30 124 kB / 25,4 dB, q50 263 kB / 32,0 dB. Krzywe zbliżone, brak błędu w murklet.
- **Decyzja:** gav1d zostaje domyślnym enkoderem AVIF (bez cgo, 3–7× szybszy, jakość porównywalna).
- `task check` (gofmt, vet, testy z `-race`) i `task smoke` (healthz + 5 formatów + traversal → 400) przechodzą. **0.2 zamknięte.**

## Zgodność z murklet (mierzona)

**Jak mierzymy:**
- `internal/plan/testdata/murklet_golden.tsv`: wyjście `murklet explain` dla 34 zapytań (w tym odrzucenia). `TestMurkletGolden` sprawdza kanoniczną formę, decyzję i ścieżkę cache (shard + digest + rozszerzenie). **Wszystkie zgodne.**
- `tools/compat`: uruchamia murklet i gorklet na tym samym korpusie i porównuje status, Content-Type, Cache-Control, Vary, X-Cache, wymiary wyjścia i PSNR po dekodowaniu jednym dekoderem. Lista zapytań: `tools/compat/queries.txt`. Korpus nie jest w repo (zdjęcia z lokalnych projektów); odtwarza się go z dowolnych JPEG/PNG w jednym katalogu.
- Wynik ostatniego przebiegu: **34/34 zgodnych** w statusie, typie, nagłówkach i wymiarach. PSNR: zdjęcia 37–53 dB, mocne zmniejszenie drobnej tekstury ok. 26 dB (wizualnie identyczne).

**Zrobione w tej rundzie:** klucz cache i kanoniczna forma zgodne z murklet (shard ze źródła, rozszerzenie `jpg`); `fit` (fill/contain/cover/scale-down), `gravity` (anchory i `fp:x:y`), `rotate`, `flip`, `dpr`, `bg`; orientacja EXIF dla JPEG; filtr auto po przycięciu; JPEG bez `bg` odrzuca alfę bez premnażania; domyślny `Cache-Control` jak u murklet.

**Znane odstępstwa (otwarte):**
- Resampling obrazów z częściową alfą różni się od murklet (PSNR ok. 20–30 dB, bez wizualnej różnicy w testach). Premnażanie nie jest przyczyną (sprawdzone, pogarsza nearest). Wymaga porównania z semantyką `fast_image_resize`.
- EXIF orientation: JPEG, PNG (`eXIf` tylko przed pierwszym IDAT) i WebP (tylko pliki VP8X), zgodnie z murklet. Zrobione w gork-s9j.
- Klucz cache nie zawiera wersji implementacji: po zmianie kodu stare warianty z dysku mogą zostać zwrócone. Murklet ma `CANONICAL_SPEC_VERSION`; trzeba dodać wersję implementacji albo czyścić cache przy zmianie.

**Nie zrobione (kolejność):**
1. ~~Filtry pikselowe~~ **zrobione (gork-057):** parsowanie i zakresy jak murklet, kanon w tej samej kolejności, formuły z murklet i crate `image` 0.25.9 (box blur, gaussian unsharp, LUT-y f32). Golden: 20 nowych wierszy z `murklet explain`. Compat na żywo: 17 zapytań z filtrami, 0 różnic, PSNR 35–55 dB, `+Inf` dla threshold i skrajnych wartości. Znana odchyłka: `tint` ~35 dB (rozbieżność kodeków JPEG, nie formuły; do sprawdzenia przy 0.7).
2. Watermarki: `[watermarks]`, `wm`, `wm_pos`, `wm_opacity`, `wm_scale`.
3. Presety z geometrią (`fit`, `gravity`, `rotate`, `dpr`, `bg`, filtry).
4. Polityki per origin (`[origins.local.policy]`, `presets_only`, `allowed_formats`, `max_dim`, `default_wm`) i `gorklet test-policy`.
5. Origin HTTP(S) z allowlistą i SSRF, origin S3 z SigV4, `s3://`.
6. `POST /cache/purge?url=`, TTL, budżet dyskowy z eviction, raw-source cache.
7. Odporność: limity współbieżności, kolejka z `503 Retry-After`, timeouty `504`, budżety pamięci, metryki tych zdarzeń.
8. Nagłówki diagnostyczne (`X-Original-*`, `X-Processed-*`, `X-Size-Reduction`, `X-Format`, `X-Quality`, `X-Resize-Filter`) przy `diagnostic_headers`.
9. Animacje: `animation_policy` (first_frame / passthrough).
10. Benchmarki `testing.B`.

**0.3 — presety, obserwowalność, explain: zrobione (z wyjątkami)**
- Konfiguracja `gorklet.toml` (`pelletier/go-toml/v2`, `DisallowUnknownFields`, błąd wskazuje nazwę klucza). Flagi zastąpione plikiem. Sekrety z env nadpisują plik.
- Walidacja przy starcie: limity > 0, `log_format`, nazwy i zakresy presetów, format i filtr presetu.
- Presety: `preset=<nazwa>`, jawne `w`/`h`/`q`/`f`/`filter` nadpisują preset. Klucz liczony po rozwiązaniu, więc preset i zapytanie równoważne dają ten sam wariant w cache.
- Logi per żądanie (`slog`, `pretty` albo `json`): origin, format, cache, status, duration_ms. Nie logujemy query, więc sig i token nie wyciekają.
- `GET /metrics` (Prometheus 0.0.4): `gorklet_load_requests_total{cache,status}`, `gorklet_transforms_total{origin,format}`, `gorklet_in_flight_transforms`, `gorklet_transform_duration_seconds` (histogram), `gorklet_cache_cleanups_total`, `gorklet_cache_errors_total`. Zrobione na atomach, bez `client_golang`, żeby nie dokładać zależności.
- `gorklet explain '<query>' [config]`: pokazuje decyzję (sign, preset, origin, format, klucz) bez I/O i bez czytania pliku. Exit 0 allow, 1 deny. Ta sama funkcja `plan.Resolve` co serwer, więc wynik jest zgodny z `/load`.
- `gorklet sign`, `gorklet -check`.
- `task smoke` używa TOML i sprawdza preset oraz metryki. Odmawia startu, gdy port jest zajęty (wcześniej test trafił w stary proces).

**Odstępstwa od planu w 0.3:** brak benchmarków `testing.B` (do zrobienia w 0.7, razem z limitami). `gorklet explain` nie sprawdza, czy plik źródłowy istnieje (to byłoby I/O); ścieżka jest sprawdzana leksykalnie.

**Znane luki 0.1 (wejdą w kolejnych milestone'ach):**
- Brak EXIF orientation (murklet ją normalizuje), brak `rotate`, `fit`, `gravity`, `dpr`, `bg` (0.4).
- Filtry `box`, `hermite`, `bspline`, `gaussian`, `lanczos` mapowane przez `disintegration/imaging`. Odpowiedniki są, ale wyniki nie są bit-exact z `fast_image_resize`.
- Brak limitów współbieżności i budżetów pamięci (0.7/0.9).
- Brak origin HTTP i S3 (0.4).
- Wymaga **Go 1.27** (`go-webp/v2` tego wymaga); lokalnie toolchain 1.27.0 został pobrany automatycznie.
- Brak repo git; nic nie zacommitowane.

Cel: funkcjonalny odpowiednik [murklet](../murklet) (image proxy, Rust) w Go.
Źródło prawdy dla zachowania: `murklet/specs/01..22` i `murklet/docs/adr/0001..0005`.
Ten plik to kolejność pracy i mapowanie na Go, nie specyfikacja.

## Zasady

- Kontrakt HTTP (`/load`, nagłówki, kody 200/304/401/415/503, format parametrów) identyczny z murklet, żeby ten sam URL dawał ten sam wynik i ten sam klucz cache.
- Ten sam format `murklet.toml` (strict unknown fields), ten sam `sig` HMAC-SHA256 nad surowym query stringiem.
- Ten sam kanoniczny klucz wariantu (blake3 nad kanoniczną specyfikacją), więc cache nie rozjeżdża się między implementacjami.
- Bez cgo w rdzeniu (odpowiednik "pure-Rust" z ADR 0001), chyba że decyzja poniżej mówi inaczej.

## Mapowanie komponentów

| murklet (Rust) | gorklet (Go) |
| --- | --- |
| axum / hyper | `net/http` (Go 1.22+ routing z metodami) |
| tokio, `spawn_blocking` | goroutines + semafor (`golang.org/x/sync/semaphore`) |
| `image` + `fast_image_resize` (SIMD) | `golang.org/x/image/draw` (Catmull-Rom, Lanczos, …); bez SIMD |
| `image` decode/encode JPEG/PNG/GIF/WebP | stdlib `image/jpeg`, `image/png`, `image/gif`; WebP: `github.com/kolesa-team/go-webp/v2` (encode + decode, pure Go, bez cgo, zgodny z libwebp 1.6 w dekodowaniu) |
| `ravif`/`rav1e` AVIF | `github.com/gen2brain/gav1d/avif` (enkoder i dekoder, pure Go, bez cgo; mały projekt, enkoder all-intra 8-bit; jakość do zmierzenia względem rav1e) |
| `reqwest` (rustls) | `net/http` z własnym `Dialer`/`Transport` pod SSRF |
| `hmac`/`sha2`/`subtle` | `crypto/hmac`, `crypto/sha256`, `crypto/subtle` |
| `blake3` | `lukechampine.com/blake3` albo `github.com/zeebo/blake3` |
| `toml` + serde | `github.com/pelletier/go-toml/v2` z `DisallowUnknownFields` |
| `tracing` pretty/json | `log/slog` (handler text/json) |
| Prometheus | `github.com/prometheus/client_golang` |
| Criterion | `testing.B` |
| Taskfile | `Taskfile.yml` (ten sam styl) lub `Makefile` |

Różnice, które zaakceptujemy świadomie (opisać w README gorklet):
- brak SIMD w resamplerze: wolniej, te same kernele, wynik może różnić się o ±1 LSB,
- bajty WebP z encodera nie są identyczne z `cwebp` (rozmiar i PSNR bliskie, patrz README go-webp), więc golden test WebP porównuje dekodowany piksel, a nie bajty,
- `image.Decode` dla GIF/PNG/JPEG może mieć inne limity pamięci niż `image` w Rust: trzeba je jawnie egzekwować przed dekodowaniem (header guard).

## Decyzje potrzebne od Ciebie

1. **AVIF:** proponowany `gav1d` (pure Go, enkoder i dekoder). Plan: w 0.2 zmierzyć jakość i czas względem `ravif` na tym samym zestawie obrazów. Jeśli wynik zadowalający, zostaje bez cgo i bez taga. Jeśli nie: a) cgo + libavif, albo b) build tag `avif` z 415 w domyślnej binarce, jak w murklet bez feature `avif`.
2. **WebP encode:** zrobione, `kolesa-team/go-webp/v2` bez cgo, bez taga. Do potwierdzenia tylko: czy akceptujesz zależność z MIT i ok. 330 gwiazdkami zamiast własnej implementacji.
3. **Repo:** osobne repo `gorklet` na GitHubie, czy monorepo? Konwencje commitów zostawiam jak w murklet (`docs/conventions.md`).

## Kolejność (milestones jak w murklet)

- **0.1 Core proxy:** `/healthz`, `/load` z `w`, `h`, `q`, `f` (jpeg/png/gif), origin `local` z traversal rejection i symlink containment, `sig` HMAC, cache FS shardowany z coalescingiem (`singleflight`), `ETag`/`304`/`Cache-Control`.
2. **0.2 Negocjacja i dev:** `Accept` (AVIF > WebP > JPEG > PNG), WebP i AVIF przez go-webp i gav1d, pomiar jakości AVIF względem rav1e, Taskfile, smoke test.
3. **0.3 Presety i obserwowalność:** `[presets.*]`, `explain` (CLI), `slog` pretty/json, Prometheus `/metrics`, benchmarki.
4. **0.4 HTTP origin + S3 + geometria + filtry + eviction:** origin `http` z allowlistą, DNS pinning i walidacją redirectów (SSRF), origin `s3` z SigV4 (własna implementacja albo `aws-sdk-go-v2` tylko do podpisu), `fit` (fill/contain/cover/scale-down), `gravity` i `fp:`, `rotate`, `dpr`, `bg`, filtry kolorów, eviction TTL + disk budget.
5. **0.5 Creative filtry, watermarki, hardening:** `duotone`, `posterize`, `threshold`, `pixelate`, `vignette`, `[watermarks]` ładowane przy starcie, raw-source cache, backpressure (`503` + `Retry-After`), `gorklet sign`.
6. **0.6 Polityki per origin:** `[origins.<kind>.policy]` z `presets_only`, `POST /cache/purge?url=` (O(1) po source bucket), `gorklet test-policy` z plikiem testów.
7. **0.7 Izolacja zasobów:** `murklet_cache_errors_total`-odpowiednik, limity fetch/pending/bytes, epoki invalidacji (`InvalidationTracker`) przeciw wyścigom purge vs write.
8. **0.8 Pressure observability i testy:** liczniki odrzuceń, gauge in-flight, testy stresowe (`-race`), fuzz (`testing.F`) na parserze query i SSRF.
9. **0.9 Budżety pamięci przed alokacją:** `ByteBudget` egzekwowany przed `make` i przy każdym chunku streamu.
10. **0.10 Embedding:** odpowiednik `Murklet.Load` jako pakiet `gorklet` (publiczne API), build tagi dla origin/AVIF.

Definicja "gotowe" dla każdego milestone: testy jednostkowe + integracyjne przechodzą, `-race` czysty, ten sam URL z murklet i gorklet daje ten sam klucz cache i ten sam nagłówek `ETag` dla przypadków z `policy-tests.example.toml` (do porównania: wspólny zestaw golden URL-i).

## Poza zakresem (jak w murklet)

DAM, edytor, generowanie obrazów, API gateway, dashboard.
