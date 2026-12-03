package main

import (
	"context"
	"fmt"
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

var _ = Describe("BuyAndHold", func() {
	var (
		spy    = asset.Asset{CompositeFigi: "FIGI-SPY", Ticker: "SPY"}
		ief    = asset.Asset{CompositeFigi: "FIGI-IEF", Ticker: "IEF"}
		assets = assetList{spy, ief}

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

		for _, dailyGain := range []float64{0.1, 0} {
			price := make([]float64, len(times))
			zero := make([]float64, len(times))
			one := make([]float64, len(times))
			volume := make([]float64, len(times))

			for idx := range times {
				price[idx] = 100 + dailyGain*float64(idx)
				one[idx] = 1
				volume[idx] = 1_000_000
			}

			columns = append(columns, price, price, price, price, zero, one, volume)
		}

		frame, err := data.NewDataFrame(times, assets, metrics, data.Daily, columns)
		Expect(err).NotTo(HaveOccurred())

		provider = data.NewTestProvider(metrics, frame)
	})

	// run backtests March 2023 through December 2024 and returns the portfolio.
	run := func(preset string, params map[string]string, opts ...engine.Option) portfolio.Portfolio {
		eng := engine.New(&BuyAndHold{}, append([]engine.Option{
			engine.WithDataProvider(provider),
			engine.WithAssetProvider(assets),
			engine.WithInitialDeposit(100_000),
		}, opts...)...)
		Expect(engine.ApplyParams(eng, preset, params)).To(Succeed())

		result, err := eng.Backtest(context.Background(),
			time.Date(2023, 3, 10, 0, 0, 0, 0, nyc), time.Date(2024, 12, 31, 23, 0, 0, 0, nyc))
		Expect(err).NotTo(HaveOccurred())

		return result
	}

	// tradeMonths returns each month that has a buy or a sell, in order.
	tradeMonths := func(result portfolio.Portfolio) []string {
		var months []string

		for _, txn := range result.Transactions() {
			if txn.Type == asset.BuyTransaction || txn.Type == asset.SellTransaction {
				months = append(months, txn.Date.In(nyc).Format("2006-01"))
			}
		}

		return slices.Compact(months)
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

	It("buys at the first month-end and rebalances every December by default", func() {
		result := run("SixtyForty", nil)
		Expect(tradeMonths(result)).To(Equal([]string{"2023-03", "2023-12", "2024-12"}))
	})

	It("never trades after the first purchase with --rebalance=false", func() {
		result := run("SixtyForty", map[string]string{"rebalance": "false"})
		Expect(tradeMonths(result)).To(Equal([]string{"2023-03"}))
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
