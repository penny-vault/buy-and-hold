package main

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/penny-vault/pvbt/tradecron"
)

func TestBuyAndHold(t *testing.T) {
	tradecron.SetMarketHolidays(nil)
	RegisterFailHandler(Fail)
	RunSpecs(t, "BuyAndHold Suite")
}
