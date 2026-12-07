import { test } from 'node:test'
import assert from 'node:assert/strict'
import { decimalToMinor, formatMoney } from '../src/money.mjs'

test('exact decimal input and display above Number safe range', () => {
  assert.equal(decimalToMinor('90071992547409.93'), '9007199254740993')
  assert.equal(formatMoney('9007199254740993', 'USD'), 'US$ 90,071,992,547,409.93')
  assert.equal(decimalToMinor('0000.5'), '50')
  assert.equal(decimalToMinor('0'), '0')
  assert.equal(decimalToMinor('92233720368547758.07'), '9223372036854775807')
})
test('ambiguous/invalid/overflow input rejected without rounding', () => {
  for (const input of ['1,2', '2,500.00', '1.999', '1e3', '-1', '', '1.', '92233720368547758.08']) {
    assert.throws(() => decimalToMinor(input))
  }
})
