# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.3] - 2026-12-07

### Changed
- Upgrade pvbt dependency to v0.16.1

## [0.4.2] - 2026-12-06

### Changed
- Upgrade pvbt dependency to v0.16.0

## [0.4.1] - 2026-12-06

### Changed
- Upgrade pvbt dependency to v0.15.1

## [0.4.0] - 2026-12-03

### Changed
- Buy on the first trading day on or after the start date instead of the first month-end; this changes backtest results
- Upgrade pvbt dependency to v0.14.0

### Fixed
- Buy holdings that are not trading yet at the start on the first day they trade, keeping their share in cash until then

## [0.3.0] - 2026-12-02

### Added
- `--rebalance=false` turns off the December rebalance

### Changed
- Upgrade pvbt dependency to v0.13.0
- Update other dependencies to latest

### Fixed
- Buy at the first month-end instead of the first December; this changes backtest results

## [0.2.6] - 2026-07-14

### Changed
- Sync embedded strategy Version/VersionDate with this release

## [0.2.5] - 2026-07-14

### Changed
- Upgrade pvbt dependency to v0.12.2

## [0.2.4] - 2026-07-14

### Changed
- Upgrade pvbt dependency to v0.12.1
- Update other dependencies to latest

## [0.2.3] - 2026-05-28

### Changed
- Upgrade pvbt dependency to v0.10.3
- Update other dependencies to latest

## [0.2.2] - 2026-05-26

### Changed
- Upgrade pvbt dependency to v0.10.2
- Update other dependencies to latest

## [0.2.1] - 2026-05-05

### Changed
- Upgrade pvbt dependency to v0.9.3

## [0.2.0] - 2026-05-04

### Changed
- Upgrade pvbt dependency to v0.9.2

## [0.1.2] - 2026-05-03

### Fixed
- Build with Go 1.25.6+ (was 1.26.1+).

## [0.1.1] - 2026-05-02

### Fixed
- Annual rebalance schedule: tradecron has no `@yearend` directive, so the
  strategy now uses `@monthend` and filters to December in `Compute`,
  producing a rebalance on the last trading day of each calendar year.

## [0.1.0] - 2026-05-02

### Added
- Initial release of Buy and Hold strategy
- User-specified tickers and weights via the `holdings` parameter (default `SPY:1.0`)
- Annual rebalancing back to target weights at year-end
- SP500, SixtyForty, and ThreeFund presets

[0.4.0]: https://github.com/penny-vault/buy-and-hold/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.6...v0.3.0
[0.2.6]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.5...v0.2.6
[0.2.5]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.2...v0.2.3
[0.2.1]: https://github.com/penny-vault/buy-and-hold/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/penny-vault/buy-and-hold/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/penny-vault/buy-and-hold/releases/tag/v0.1.2
[0.1.1]: https://github.com/penny-vault/buy-and-hold/releases/tag/v0.1.1
[0.1.0]: https://github.com/penny-vault/buy-and-hold/releases/tag/v0.1.0
