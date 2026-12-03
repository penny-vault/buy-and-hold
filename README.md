# Buy and Hold

The **Buy and Hold** strategy allocates capital across a user-specified list of tickers and weights, then by default rebalances back to those target weights once per year. It is the simplest possible benchmark for any active strategy and a useful building block for static portfolios such as the classic 60/40 or three-fund constructions.

## Rules

1. On the first trading day on or after the start date, buy the target weights.
2. On the last trading day of each calendar year, rebalance to the target weights, unless **Rebalance** is off.
3. Hold the positions in between.

If a holding has no price yet at the first purchase, its share stays in cash. It is bought on the first day it trades.

After its first purchase, each holding trades at most once per year.

## Parameters

- **Holdings**: comma-separated `TICKER:WEIGHT` pairs (default: `SPY:1.0`).
  - Weights must not be negative and must sum to no more than `1.0`.
  - Anything below `1.0` is held as cash.
  - Example: `SPY:0.6,IEF:0.4` for a classic 60/40 split.
- **Rebalance**: rebalance to the target weights every December (default: `true`). When off, the strategy never trades again after the first purchase, except to buy holdings that were not yet available.

## Presets

- **SP500**: `SPY:1.0`
- **SixtyForty**: `SPY:0.6,IEF:0.4`
- **ThreeFund**: `VTI:0.6,VXUS:0.3,BND:0.1`

## Why annual rebalancing

Rebalancing more frequently churns the portfolio without materially improving the risk/return profile of a static-weight strategy, while annual rebalancing is tax-efficient (long-term capital gains apply to any sales) and keeps trading costs negligible.
