# Gotorr



Gotorr is an Go terminal app for searching torrent metadata across a small set of curated public catalogs. It presents results in a colorful, keyboard-driven interface with each result's source, rights basis, payload size, and `.torrent` URL.

This version is search-only. It fetches catalog listings and `.torrent` metadata so it can identify the content and its size, but it does not download the content described by a torrent or connect to peers.

<img  height="800" alt="Screenshot 2026-12-09 155619" src="https://github.com/user-attachments/assets/b439be97-eb01-4d6e-9aec-7b59b92818d7" />

## Catalogs

- **Debian:** the official current amd64 CD torrent directory.
- **Ubuntu:** official release directories listed by `releases.ubuntu.com`.
- **Fedora:** Fedora 45's official torrent listing.
- **Internet Archive:** items with torrent metadata whose reported license URL matches the app's allowlist: CC0, Public Domain Mark, CC BY 3.0/4.0, or CC BY-SA 3.0/4.0.

Internet Archive license information is reported by the catalog and is not independently verified. Check the source and applicable terms before using any result.

## Requirements

- Go 1.24 or newer
- Internet access to search the catalogs

## Run

From the repository directory:

```sh
go run .
```

Type a title or keyword and press **Enter** to search. Use **Up/Down** to select a result, **Enter** to view its details, **Esc** to close the details, and **Ctrl+C** to exit. Search results are capped at 20 per catalog. Catalog/network errors are shown in the interface.
