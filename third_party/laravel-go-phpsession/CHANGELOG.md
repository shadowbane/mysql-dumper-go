# Changelog

All notable changes to this package will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this package adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Release tags look like `vX.Y.Z`.

## [Unreleased]

## [0.1.0] - 2026-12-05

### Added

- `laravel-php` session driver for go.laravel.com v0.2.0. It reads and writes a PHP Laravel app's Redis sessions in PHP's own format (`serialize()`, optionally `encrypt()`ed) under `REDIS_PREFIX + CACHE_PREFIX + <session id>`. It is built on go.laravel.com's `redis.SessionStore`.
- `phpsession.New[U](users)` package, which registers the driver and its settings from Laravel's own environment variable names.
- Login sharing both ways: PHP's `login_<guard>_<sha1>` and `password_hash_<guard>` ⇄ Laravel Go's `_auth.web.id` and fingerprint. Go accepts a PHP login only when the user exists and, if the session carries a password hash, it matches.
- Remember-me sharing both ways. The browser holds only PHP's `remember_web_<sha1>` cookie. A web middleware turns it into Laravel Go's `remember_web` for the guard, and turns the guard's `remember_web` back into PHP's cookie. Logging out on either app ends remember-me on both.
- Flash data, old input, previous URL, CSRF token and validation errors (`ViewErrorBag` ⇄ Laravel Go error bags) shared both ways.
- Inertia session data shared both ways: `inertia.flash_data` is converted between inertia-laravel's values and Laravel Go's JSON strings, and `inertia.clear_history` passes through.
- Lossless PHP serializer and a three-way merge on write (the snapshot at read, Go's session, Redis now). Attributes Go didn't change keep their original bytes, including after a Go login regenerates the session id, and concurrent PHP changes are kept.
- Startup checks for `APP_KEY`, `SESSION_COOKIE`, `REDIS_PREFIX` and `SESSION_SERIALIZATION`.
- `PHPSESSION_KEY_PREFIX` to set the full session key prefix.
- MIT license.
- Unit tests, plus a live two-way test against a real Laravel 13 app and Valkey (`testdata/live`), with `SESSION_ENCRYPT` on and off. It covers Inertia flash data, clear history and old input both ways. Its remember-me steps use one cookie jar for both apps, as a browser does.

### Security

- PHP values Go has no type for travel through Go as markers signed with an HMAC key derived from `APP_KEY`. Only markers with a valid signature are written back as raw PHP values, so request data cannot inject PHP objects.
- A PHP session Go can't read (different key, JSON serialization, PHP references) is treated as a guest and is never overwritten or deleted.
- A PHP attribute named `_auth` or `_phpsession` is never shown to Laravel Go, so it can't pose as a Go login.
- Password hashes, remember tokens and signatures are compared in constant time.
- A remember cookie sent as Laravel Go's `remember_web` by the client is ignored. Go hands a PHP remember cookie to its guard only after checking the user, token and password hash, and never deletes one it didn't accept.

[Unreleased]: https://github.com/shadowbane/laravel-go-phpsession/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/shadowbane/laravel-go-phpsession/releases/tag/v0.1.0
