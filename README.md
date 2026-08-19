# Scout

Simple Go command line app that fetches a web page and prints every anchor URL found in its HTML.

## Usage

```sh
go run . https://example.com
```

Each discovered link is printed on its own line. Relative links are resolved against the page URL.
