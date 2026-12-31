package service

import (
	"math"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/shopspring/decimal"
)

const defaultBalanceRechargeMultiplier = 1.0

func normalizeBalanceRechargeMultiplier(multiplier float64) float64 {
	if math.IsNaN(multiplier) || math.IsInf(multiplier, 0) || multiplier <= 0 {
		return defaultBalanceRechargeMultiplier
	}
	return multiplier
}

func calculateCreditedBalance(paymentAmount, multiplier float64) float64 {
	return decimal.NewFromFloat(paymentAmount).
		Mul(decimal.NewFromFloat(normalizeBalanceRechargeMultiplier(multiplier))).
		Round(2).
		InexactFloat64()
}

func paymentAmountToleranceDecimalForCurrency(currency string) decimal.Decimal {
	minorUnit := payment.CurrencyMinorUnit(currency)
	if minorUnit <= 2 {
		return decimal.NewFromFloat(amountToleranceCNY)
	}
	return decimal.New(5, -int32(minorUnit+1))
}

// Compare the decimal representations of provider amounts, rather than the
// binary float subtraction, so the exact tolerance boundary stays inclusive.
func paymentAmountDiffBeyondTolerance(actual, expected float64, currency string, absolute bool) bool {
	if math.IsNaN(actual) || math.IsInf(actual, 0) || math.IsNaN(expected) || math.IsInf(expected, 0) {
		return true
	}
	diff := decimal.NewFromFloat(actual).Sub(decimal.NewFromFloat(expected))
	if absolute {
		diff = diff.Abs()
	}
	return diff.GreaterThan(paymentAmountToleranceDecimalForCurrency(currency))
}

func paymentAmountDiffExceedsTolerance(actual, expected float64, currency string) bool {
	return paymentAmountDiffBeyondTolerance(actual, expected, currency, true)
}

func paymentAmountExceedsByMoreThanTolerance(amount, limit float64, currency string) bool {
	return paymentAmountDiffBeyondTolerance(amount, limit, currency, false)
}

func calculateGatewayRefundAmount(orderAmount, payAmount, refundAmount float64, currency string) float64 {
	if orderAmount <= 0 || payAmount <= 0 || refundAmount <= 0 {
		return 0
	}
	fractionDigits := int32(payment.CurrencyMaxFractionDigits(currency))
	if !paymentAmountDiffExceedsTolerance(refundAmount, orderAmount, currency) {
		return decimal.NewFromFloat(payAmount).Round(fractionDigits).InexactFloat64()
	}
	return decimal.NewFromFloat(payAmount).
		Mul(decimal.NewFromFloat(refundAmount)).
		Div(decimal.NewFromFloat(orderAmount)).
		Round(fractionDigits).
		InexactFloat64()
}
