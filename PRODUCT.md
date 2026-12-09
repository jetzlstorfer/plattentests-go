# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Listeners browse weekly album reviews and highlighted tracks. The playlist
operator signs in to create or replace the configured test and production
Spotify playlists.

## Product Purpose

Present Plattentests.de weekly album highlights, make the saved highlights
available on returning/offline visits, and create Spotify playlists from the
highlighted tracks.

## Positioning

The app connects Plattentests.de's weekly editorial highlights to Spotify track
matching and playlist creation.

## Operating Context

The PWA is primarily used on phones and may be reopened with no network or a
cold API container. Browse the latest saved week first; archive search and
playlist creation require an internet connection.

## Capabilities and Constraints

- Highlights and the last playlist run are saved in IndexedDB for offline reads.
- Archive search is online-only; only the saved weekly snapshot is locally
  searchable.
- Playlist creation requires MSAL sign-in, API authorization, and an owner
  allow-list. Production replacement requires explicit confirmation.
- Ingestion and playlist processing run independently of the PWA.
- Browser storage can be evicted; first use requires a network connection.

## Brand Commitments

The product name is Plattentests. The user-approved PWA world is The Listening
Crate: Record Crate discovery combined with Listening Room tactility. Mineral
sage light mode and charcoal-olive dark mode frame real source album sleeves,
vinyl, and a physical turntable. Preserve recognizable red identity accents and
the original red rating sticker with white numerals in both modes. Keep this
record-store character practical for phone-first browsing; DESIGN.md records
the implemented system.

## Evidence on Hand

The source is Plattentests.de weekly review content. Spotify search results and
playlist run outcomes are the available evidence for track matching. No customer
testimonials or independent performance measurements are provided.

## Product Principles

- Render valid saved data before waiting for network freshness checks.
- Explain freshness and offline limitations honestly.
- Keep playlist side effects authenticated, allow-listed, and server-side.
- Preserve track-match misses in the run summary instead of hiding them.
