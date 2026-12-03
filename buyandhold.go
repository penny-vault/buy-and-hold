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
	"slices"
	"strings"
	"time"

	"github.com/penny-vault/pvbt/engine"
	"github.com/penny-vault/pvbt/portfolio"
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

func (s *BuyAndHold) Setup(_ *engine.Engine) {}

func (s *BuyAndHold) Describe() engine.StrategyDescription {
	return engine.StrategyDescription{
		ShortCode:   "bnh",
		Description: description,
		Source:      "",
		Version:     "1.1.0",
		VersionDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		Schedule:    "@monthend",
		Benchmark:   "SPY",
	}
}

func (s *BuyAndHold) Compute(ctx context.Context, eng *engine.Engine, strategyPortfolio portfolio.Portfolio, batch *portfolio.Batch) error {
	// Ask the portfolio rather than remembering the purchase on the strategy,
	// so that a live restart does not buy twice.
	firstPurchase := len(strategyPortfolio.Holdings()) == 0

	// Annual rebalance: tradecron has no @yearend directive, so use @monthend
	// and filter to December here.
	annualRebalance := s.Rebalance && eng.CurrentDate().Month() == time.December

	if !firstPurchase && !annualRebalance {
		return nil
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
