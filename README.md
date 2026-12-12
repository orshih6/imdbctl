# imdbctl

IMDb from the terminal: titles with their rating (stars out of 10 and votes), release dates,
runtime, genres, plot, cast and characters, directors and writers, awards, budget and box
office, episodes, user reviews, people, filmographies, the charts (Top 250, Most Popular),
the release calendar, and poster and photo links you can download. It is also an
[MCP](https://modelcontextprotocol.io) server, so Claude or another assistant can do the same.

It reads the GraphQL API IMDb's own website uses: no account, no API key, and it only reads.

> **Unofficial.** imdbctl is not made, endorsed or supported by IMDb or Amazon. IMDb's API
> answers with this notice: *"Public, commercial, and/or non-private use of the IMDb data
> provided by this API is not allowed."* Use imdbctl for yourself, non-commercially, and read
> [IMDb's terms for using its data](https://help.imdb.com/article/imdb/general-information/can-i-use-imdb-data-in-my-software/G5JTRESSHJBBHTGX)
> before building anything on it. The API is undocumented and can change without warning.

## Install

```bash
go install github.com/orshih6/imdbctl/cmd/imdbctl@latest
```

or `make build` for `bin/imdbctl`. Go 1.27+.

## Use

A title takes an IMDb id (`tt1375666`), an imdb.com link, or a name to search for (the first
title found is used). People work the same with `nm…` ids. Every command takes `--json`.

```bash
imdbctl search inception                       # titles and people
imdbctl title inception                        # everything about one title
imdbctl title "breaking bad" --cast 30
imdbctl cast tt1375666 -n 100 --posters        # the full cast, with photo links
imdbctl episodes "breaking bad" --season 5     # air dates and ratings
imdbctl reviews tt1375666 --sort date -n 5
imdbctl person "christopher nolan"             # birth, bio, awards, known for
imdbctl credits nm0634240 --as director        # filmography, newest first
imdbctl chart                                  # Top 250 movies
imdbctl chart popular-tv -n 20 --posters
imdbctl coming --tv                            # release calendar
imdbctl discover --genre Sci-Fi --type movie --year 2020-2024 --min-rating 8 --min-votes 50000 --sort rating
imdbctl discover --country MN --sort votes     # by country of origin, language, keyword, …
imdbctl poster inception tt0133093 --download ./posters --width 600
imdbctl images nm0634240 -n 50 --download ./nolan
```

```
$ imdbctl title inception
Inception (2010)
Movie · PG-13 · 2h 28m
★ 8.8/10 from 2.9M votes · Metascore 74 · Popularity #113

Released    2010-07-16 (United States)
Genres      Adventure, Sci-Fi, Thriller
Director    Christopher Nolan
Writer      Christopher Nolan
Stars       Leonardo DiCaprio, Joseph Gordon-Levitt, Elliot Page, Ken Watanabe
Awards      Won 4 Oscars · 160 wins, 380 nominations
Budget      $160,000,000
Gross       worldwide $863,656,719 · US & Canada $292,587,330
…
Poster      https://m.media-amazon.com/images/M/…._V1_.jpg
```

Charts: `top`, `popular`, `top-tv`, `popular-tv`, `bottom`, `top-english`, `top-indian`,
`top-malayalam`, `top-tamil`, `top-telugu`. Long lists print `more: --after <cursor>`; pass
it back (with the same filters) for the next page.

Poster and image links point at IMDb's image server. `--width N` asks it for a scaled copy;
the link without a size is the original. Downloads only ever go to IMDb's image hosts.

`--lang` sets the language of titles and plots (e.g. `--lang de-DE`). Exit statuses: 3 not
found, 4 IMDb refused the request, 5 IMDb could not be reached, 130 interrupted.

## MCP server

```bash
claude mcp add imdb -- imdbctl mcp                   # stdio, for Claude Code
IMDBCTL_MCP_TOKEN=$(openssl rand -hex 24) imdbctl mcp --http :8814   # streamable HTTP
```

Over HTTP every request to `/mcp` needs `Authorization: Bearer $IMDBCTL_MCP_TOKEN`
(16+ characters); `GET /healthz` answers `ok` without it. The image
`ghcr.io/orshih6/imdbctl` runs `mcp --http :8814` as a non-root user and keeps no state.

Tools, all read-only: `search_imdb`, `get_title`, `get_cast`, `get_episodes`, `get_reviews`,
`get_images`, `get_poster` (returns the poster as an image the assistant can see),
`get_person`, `get_filmography`, `get_chart`, `coming_soon`, `discover_titles`.

## Develop

```bash
make check     # gofmt, vet, tests (offline, against a fake API)
go test -tags live ./internal/imdb/ -v    # against the real IMDb API
```

## License

MIT
