
```
 ▄████████  ▄████████  ▄███████▄  ███    ███  ██████████ 
███    ███ ███    ███ ███     ███ ███    ███     ███     
███    █▀  ███    █▀  ███     ███ ███    ███     ███     
████████▄  ███        ███     ███ ███    ███     ███     
     █████ ███    █▄  ███     ███ ███    ███     ███     
███    ███ ███    ███ ███     ███ ███    ███     ███     
 ▀████████▀ ▀████████  ▀███████▀   ▀████████     ███     

```

Simple Go command line app that fetches a web page and prints same-domain anchor URLs found in its HTML with their status codes.

## Usage

```sh
go run . https://example.com
```

Each discovered same-domain link is printed on its own line with the URL and status code separated by a tab. Relative links are resolved against the page URL.



## ideas
* webapp UI harness (interactive progress updates via htmx, to contrast with SPAs)
* report on "heavy" images
* flags an image not using a crop
* images without alt text (but not trying to be a replacement for a proper SEO tool...)
* checking for excessive video sizes (any asset really)
* run on demand (after deployments)
* check for any unexpected tags (like an RTE macro that hasn't rendered correctly), fringe case tho


