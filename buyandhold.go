// Copyright 2026
// SPDX-License-Identifier: Apache-2.0
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/penny-vault/pvbt/asset"
	"github.com/penny-vault/pvbt/data"
	"github.com/penny-vault/pvbt/engine"
	"github.com/penny-vault/pvbt/portfolio"
	"github.com/penny-vault/pvbt/tradecron"
)

//go:embed README.md
var description string

// BuyAndHold allocates to a user-specified set of tickers and weights and,
// unless Rebalance is off, returns to those target weights once per year.
type BuyAndHold struct {
	Holdings  portfolio.WeightedAssetList `pvbt:"holdings" desc:"Comma-separated TICKER:WEIGHT pairs (e.g. SPY:0.6,QQQ:0.3,BND:0.1). Weights summing below 1.0 leave the remainder in cash." default:"SPY:1.0" suggest:"SP500=SPY:1.0|SixtyForty=SPY:0.6,IEF:0.4|ThreeFund=VTI:0.6,VXUS:0.3,BND:0.1"`
	Rebalance bool                        `pvbt:"rebalance" desc:"Rebalance to the target weights every December" default:"true" suggest:"SP500=true|SixtyForty=true|ThreeFund=true"`
}

func (s *BuyAndHold) Name() string { return "Buy and Hold" }

// Setup adds the days the strategy must trade on, so that it does not depend on
// the schedule it runs on.
func (s *BuyAndHold) Setup(eng *engine.Engine) {
	// The first day of the run or, if later, the first day the holding trades.
	for _, holding := range s.Holdings {
		eng.ScheduleOnFirstTrade(holding.Asset)
	}

	if !s.Rebalance {
		return
	}

	// The last trading day of each year. The run's dates are not known yet, so
	// cover every year; those before the run fall on its first day.
	market := tradecron.NewMarketStatus(&tradecron.RegularHours)

	for year := 1900; year <= time.Now().Year()+50; year++ {
		day := time.Date(year, time.December, 31, 12, 0, 0, 0, time.UTC)
		for !market.IsMarketDay(day) {
			day = day.AddDate(0, 0, -1)
		}

		eng.ScheduleOnce(day)
	}
}

func (s *BuyAndHold) Describe() engine.StrategyDescription {
	return engine.StrategyDescription{
		ShortCode:   "bnh",
		Description: description,
		Source:      "",
		Version:     "1.2.0",
		VersionDate: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		Schedule:    "@monthend",
		Benchmark:   "SPY",
	}
}

func (s *BuyAndHold) Compute(ctx context.Context, eng *engine.Engine, strategyPortfolio portfolio.Portfolio, batch *portfolio.Batch) error {
	// Ask the portfolio rather than remembering the purchase on the strategy,
	// so that a live restart does not buy twice.
	firstPurchase := len(strategyPortfolio.Holdings()) == 0

	// Annual rebalance: tradecron has no @yearend directive, so use @monthend
	// and filter to December here. Compute can run on any day, so check for the
	// month-end too.
	monthEnd, err := tradecron.New(tradecron.AtMonthEnd, tradecron.RegularHours)
	if err != nil {
		return fmt.Errorf("creating month-end schedule: %w", err)
	}

	today := eng.CurrentDate()
	annualRebalance := s.Rebalance && today.Month() == time.December && monthEnd.IsTradeDay(today) &&
		!tradedOn(strategyPortfolio, today)

	if !firstPurchase && !annualRebalance {
		return s.buyLateHoldings(ctx, eng, strategyPortfolio, batch)
	}

	justification := s.justification()
	batch.Annotate("justification", justification)

	allocation := portfolio.Allocation{
		Date:          eng.CurrentDate(),
		Members:       s.Holdings.Members(),
		Justification: justification,
	}

	if err := batch.RebalanceTo(ctx, allocation); err != nil {
		return fmt.Errorf("rebalance failed: %w", err)
	}

	return nil
}

// tradedOn reports whether the strategy already traded on the given day, which
// happens when the schedule runs it several times a day.
func tradedOn(strategyPortfolio portfolio.Portfolio, day time.Time) bool {
	return slices.ContainsFunc(strategyPortfolio.Annotations(), func(note portfolio.Annotation) bool {
		return note.Key == "justification" &&
			note.Timestamp.In(day.Location()).Format(time.DateOnly) == day.Format(time.DateOnly)
	})
}

// buyLateHoldings buys the holdings that had no price at the first purchase and
// have one now, using the cash that was left over for them.
func (s *BuyAndHold) buyLateHoldings(ctx context.Context, eng *engine.Engine, strategyPortfolio portfolio.Portfolio, batch *portfolio.Batch) error {
	var firstBuy time.Time

	bought := map[asset.Asset]bool{}

	for _, txn := range strategyPortfolio.Transactions() {
		if txn.Type == asset.BuyTransaction {
			if firstBuy.IsZero() {
				firstBuy = txn.Date
			}

			bought[txn.Asset] = true
		}
	}

	var missing []asset.Asset

	for _, holding := range s.Holdings {
		if holding.Weight > 0 && !bought[holding.Asset] && strategyPortfolio.Position(holding.Asset) == 0 {
			missing = append(missing, holding.Asset)
		}
	}

	if firstBuy.IsZero() || len(missing) == 0 {
		return nil
	}

	// Look back a week because today's close may not be published yet when live.
	recent, err := eng.Fetch(ctx, missing, portfolio.Days(7), []data.Metric{data.MetricClose})
	if err != nil {
		return fmt.Errorf("fetching recent prices: %w", err)
	}

	if !slices.ContainsFunc(missing, func(member asset.Asset) bool { return hasPrice(recent, member) }) {
		return nil
	}

	// A holding that could have been bought at the first purchase is absent for
	// another reason, such as a manual sale, so leave it alone.
	initial, err := eng.FetchAt(ctx, missing, firstBuy, []data.Metric{data.MetricClose})
	if err != nil {
		return fmt.Errorf("fetching prices at the first purchase: %w", err)
	}

	// The cash belongs to the late holdings and to the weight left unassigned.
	members := s.Holdings.Members()
	cashWeight := 1.0

	for _, weight := range members {
		cashWeight -= weight
	}

	cashWeight = max(cashWeight, 0)

	var late []asset.Asset

	for _, member := range missing {
		if !hasPrice(initial, member) {
			cashWeight += members[member]
			late = append(late, member)
		}
	}

	cash, value := strategyPortfolio.Cash(), batch.ProjectedValue()

	for _, member := range late {
		if !hasPrice(recent, member) {
			continue
		}

		justification := "buy and hold: " + member.Ticker + " became available"
		batch.Annotate("justification", justification)

		weight := cash / value * members[member] / cashWeight
		if err := batch.Allocate(ctx, member, weight, portfolio.WithJustification(justification)); err != nil {
			return fmt.Errorf("buying %s: %w", member.Ticker, err)
		}
	}

	return nil
}

// hasPrice reports whether the frame has a closing price for the asset.
func hasPrice(frame *data.DataFrame, member asset.Asset) bool {
	return slices.ContainsFunc(frame.Column(member, data.MetricClose), func(price float64) bool {
		return !math.IsNaN(price)
	})
}

// justification lists the target weights sorted by ticker.
func (s *BuyAndHold) justification() string {
	// Sort a copy: the order of Holdings is part of the recorded parameters.
	sorted := slices.Clone(s.Holdings)
	slices.SortFunc(sorted, func(left, right portfolio.WeightedAsset) int {
		return strings.Compare(left.Asset.Ticker, right.Asset.Ticker)
	})

	parts := make([]string, 0, len(sorted))
	for _, holding := range sorted {
		parts = append(parts, fmt.Sprintf("%.1f%% %s", holding.Weight*100, holding.Asset.Ticker))
	}

	return "buy and hold: " + strings.Join(parts, ", ")
}
