package main

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/penny-vault/pvbt/asset"
	"github.com/penny-vault/pvbt/data"
	"github.com/penny-vault/pvbt/engine"
	"github.com/penny-vault/pvbt/portfolio"
)

// assetList is an AssetProvider for a fixed list of assets.
type assetList []asset.Asset

func (list assetList) Assets(_ context.Context) ([]asset.Asset, error) { return list, nil }

func (list assetList) LookupAsset(_ context.Context, ticker string) (asset.Asset, error) {
	for _, member := range list {
		if member.Ticker == ticker {
			return member, nil
		}
	}

	return asset.Asset{}, fmt.Errorf("unknown ticker: %s", ticker)
}

// rescheduled is BuyAndHold on a different schedule.
type rescheduled struct {
	BuyAndHold
	schedule string
}

func (r *rescheduled) Describe() engine.StrategyDescription {
	description := r.BuyAndHold.Describe()
	description.Schedule = r.schedule

	return description
}

// scheduleEntries pairs each schedule with the trades expected from it.
func scheduleEntries() []TableEntry {
	var entries []TableEntry

	for _, schedule := range []string{
		"@daily", "@close * * *", "0 10,14 * * *", "@weekbegin", "@weekend",
		"@monthbegin", "@monthend", "@quarterbegin", "@quarterend",
	} {
		entries = append(entries,
			Entry(nil, schedule, true, []string{"2023-03-10", "2023-08-15", "2023-12-29", "2024-12-31"}),
			Entry(nil, schedule, false, []string{"2023-03-10", "2023-08-15"}))
	}

	return entries
}

var _ = Describe("BuyAndHold", func() {
	var (
		spy    = asset.Asset{CompositeFigi: "FIGI-SPY", Ticker: "SPY"}
		ief    = asset.Asset{CompositeFigi: "FIGI-IEF", Ticker: "IEF"}
		ant    = asset.Asset{CompositeFigi: "FIGI-ANT", Ticker: "ANT"}
		bee    = asset.Asset{CompositeFigi: "FIGI-BEE", Ticker: "BEE"}
		cat    = asset.Asset{CompositeFigi: "FIGI-CAT", Ticker: "CAT"}
		assets = assetList{spy, ief, ant, bee, cat}

		nyc      *time.Location
		provider *data.TestProvider
	)

	BeforeEach(func() {
		var err error

		nyc, err = time.LoadLocation("America/New_York")
		Expect(err).NotTo(HaveOccurred())

		var times []time.Time

		for day := time.Date(2022, 12, 1, 16, 0, 0, 0, nyc); day.Year() < 2025; day = day.AddDate(0, 0, 1) {
			if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
				times = append(times, day)
			}
		}

		metrics := []data.Metric{
			data.MetricClose, data.AdjClose, data.MetricHigh, data.MetricLow,
			data.Dividend, data.SplitFactor, data.Volume,
		}

		// SPY rises and IEF stays flat, so the weights drift every month.
		var columns [][]float64

		// ANT, BEE and CAT have no prices before these dates.
		listed := []time.Time{
			{}, {},
			time.Date(2023, 8, 15, 0, 0, 0, 0, nyc),
			time.Date(2024, 2, 15, 0, 0, 0, 0, nyc),
			time.Date(2023, 12, 12, 0, 0, 0, 0, nyc),
		}

		for assetIdx, dailyGain := range []float64{0.1, 0, 0, 0, 0} {
			price := make([]float64, len(times))
			zero := make([]float64, len(times))
			one := make([]float64, len(times))
			volume := make([]float64, len(times))

			for idx := range times {
				price[idx] = 100 + dailyGain*float64(idx)
				one[idx] = 1
				volume[idx] = 1_000_000

				if times[idx].Before(listed[assetIdx]) {
					price[idx] = math.NaN()
				}
			}

			columns = append(columns, price, price, price, price, zero, one, volume)
		}

		frame, err := data.NewDataFrame(times, assets, metrics, data.Daily, columns)
		Expect(err).NotTo(HaveOccurred())

		provider = data.NewTestProvider(metrics, frame)
	})

	// runFrom backtests from start through December 2024 and returns the portfolio.
	runFrom := func(start time.Time, preset string, params map[string]string, opts ...engine.Option) portfolio.Portfolio {
		eng := engine.New(&BuyAndHold{}, append([]engine.Option{
			engine.WithDataProvider(provider),
			engine.WithAssetProvider(assets),
			engine.WithInitialDeposit(100_000),
		}, opts...)...)
		Expect(engine.ApplyParams(eng, preset, params)).To(Succeed())

		result, err := eng.Backtest(context.Background(),
			start, time.Date(2024, 12, 31, 23, 0, 0, 0, nyc))
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	// run backtests from Friday, March 10, 2023.
	run := func(preset string, params map[string]string, opts ...engine.Option) portfolio.Portfolio {
		return runFrom(time.Date(2023, 3, 10, 0, 0, 0, 0, nyc), preset, params, opts...)
	}

	// tradeDays returns each day that has a buy or a sell, in order.
	tradeDays := func(result portfolio.Portfolio) []string {
		var days []string

		for _, txn := range result.Transactions() {
			if txn.Type == asset.BuyTransaction || txn.Type == asset.SellTransaction {
				days = append(days, txn.Date.In(nyc).Format(time.DateOnly))
			}
		}

		return slices.Compact(days)
	}

	It("buys SPY by default", func() {
		result := run("", nil)
		Expect(result.Holdings()).To(HaveLen(1))
		Expect(result.Holdings()).To(HaveKey(spy))
	})

	It("buys the target weights and leaves the rest in cash", func() {
		result := run("", map[string]string{"holdings": "SPY:0.5,IEF:0.2", "rebalance": "false"})

		cost := map[string]float64{}
		for _, txn := range result.Transactions() {
			if txn.Type == asset.BuyTransaction {
				cost[txn.Asset.Ticker] -= txn.Amount
			}
		}

		Expect(cost["SPY"]).To(BeNumerically("~", 50_000, 200))
		Expect(cost["IEF"]).To(BeNumerically("~", 20_000, 200))
		Expect(result.Cash()).To(BeNumerically("~", 30_000, 400))
	})

	It("lists the holdings sorted by ticker without reordering the parameter", func() {
		strategy := &BuyAndHold{}
		Expect(strategy.Holdings.UnmarshalText([]byte("SPY:0.6,IEF:0.4"))).To(Succeed())

		Expect(strategy.justification()).To(Equal("buy and hold: 40.0% IEF, 60.0% SPY"))
		Expect(strategy.Holdings[0].Asset.Ticker).To(Equal("SPY"))
	})

	It("buys on the first day and rebalances every December by default", func() {
		result := run("SixtyForty", nil)
		Expect(tradeDays(result)).To(Equal([]string{"2023-03-10", "2023-12-29", "2024-12-31"}))
	})

	It("buys on the next trading day when the start date is not one", func() {
		// January 1, 2023 is a Sunday.
		result := runFrom(time.Date(2023, 1, 1, 0, 0, 0, 0, nyc), "SixtyForty", map[string]string{"rebalance": "false"})
		Expect(tradeDays(result)).To(Equal([]string{"2023-01-02"}))
	})

	It("rebalances only at the end of December when an asset lists earlier that month", func() {
		// CAT has no prices before 2023-12-12.
		result := run("", map[string]string{"holdings": "SPY:0.5,CAT:0.5"})
		Expect(tradeDays(result)).To(Equal([]string{"2023-03-10", "2023-12-12", "2023-12-29", "2024-12-31"}))
	})

	DescribeTable("trades on the same days whatever the schedule",
		func(schedule string, rebalance bool, expected []string) {
			strategy := &rescheduled{schedule: schedule}
			strategy.Rebalance = rebalance
			strategy.Holdings = portfolio.WeightedAssetList{{Asset: spy, Weight: 0.5}, {Asset: ief, Weight: 0.3}, {Asset: ant, Weight: 0.2}}

			eng := engine.New(strategy, engine.WithDataProvider(provider),
				engine.WithAssetProvider(assets), engine.WithInitialDeposit(100_000))
			result, err := eng.Backtest(context.Background(),
				time.Date(2023, 3, 10, 0, 0, 0, 0, nyc), time.Date(2024, 12, 31, 23, 0, 0, 0, nyc))
			Expect(err).NotTo(HaveOccurred())
			Expect(tradeDays(result)).To(Equal(expected))

			// No asset trades twice on one day.
			seen := map[string]int{}
			for _, txn := range result.Transactions() {
				if txn.Type == asset.BuyTransaction || txn.Type == asset.SellTransaction {
					seen[txn.Asset.Ticker+txn.Date.In(nyc).Format(time.DateOnly)]++
				}
			}

			Expect(seen).To(HaveEach(1))
		},
		func(schedule string, rebalance bool, _ []string) string {
			return fmt.Sprintf("%s, rebalance=%t", schedule, rebalance)
		},
		scheduleEntries(),
	)

	It("never trades after the first purchase with --rebalance=false", func() {
		result := run("SixtyForty", map[string]string{"rebalance": "false"})
		Expect(tradeDays(result)).To(Equal([]string{"2023-03-10"}))
	})

	It("holds cash for unavailable assets and buys each on the day it lists", func() {
		result := run("", map[string]string{"holdings": "SPY:0.5,ANT:0.2,BEE:0.1", "rebalance": "false"})

		cost := map[string]float64{}
		day := map[string]string{}

		for _, txn := range result.Transactions() {
			if txn.Type == asset.BuyTransaction {
				cost[txn.Asset.Ticker] -= txn.Amount
				day[txn.Asset.Ticker] += txn.Date.In(nyc).Format(time.DateOnly)
			}
		}

		Expect(day).To(Equal(map[string]string{"SPY": "2023-03-10", "ANT": "2023-08-15", "BEE": "2024-02-15"}))
		Expect(cost["SPY"]).To(BeNumerically("~", 50_000, 200))
		Expect(cost["ANT"]).To(BeNumerically("~", 20_000, 200))
		Expect(cost["BEE"]).To(BeNumerically("~", 10_000, 200))
		Expect(result.Cash()).To(BeNumerically("~", 20_000, 400))
	})

	It("buys a late asset on the day it lists when rebalancing", func() {
		result := run("", map[string]string{"holdings": "SPY:0.5,ANT:0.5"})
		Expect(result.Holdings()).To(HaveKey(ant))
		Expect(tradeDays(result)).To(Equal([]string{"2023-03-10", "2023-08-15", "2023-12-29", "2024-12-31"}))
	})

	It("does not buy again when it starts with existing holdings", func() {
		account := portfolio.New(portfolio.WithCash(100_000, time.Date(2023, 3, 1, 0, 0, 0, 0, nyc)))
		account.Record(portfolio.Transaction{
			Date: time.Date(2023, 3, 1, 16, 0, 0, 0, nyc), Asset: spy,
			Type: asset.BuyTransaction, Qty: 10, Price: 100, Amount: -1_000,
		})

		result := run("SixtyForty", map[string]string{"rebalance": "false"}, engine.WithAccount(account))
		Expect(result.Holdings()).To(Equal(map[asset.Asset]float64{spy: 10}))
	})
})
