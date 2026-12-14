// Copyright © 2026 The Things Network Foundation, The Things Industries B.V.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

/* global BigInt */

// The length of each unit in nanoseconds.
const unitNanoseconds = Object.freeze({
  ms: BigInt(1e6),
  s: BigInt(1e9),
  m: BigInt(60e9),
  h: BigInt(3600e9),
})

// The number of fraction digits that converted values are rounded to, so that they keep the
// nanosecond precision of durations.
const unitFractionDigits = Object.freeze({
  ms: 6,
  s: 9,
  m: 12,
  h: 14,
})

// Matches a raw duration, e.g. `150ms`, `0.15s` or `1.5e-7s`. The unit consists only of the
// trailing letters, so that the exponent of a number is not taken as part of the unit.
const durationRegexp = /^(.*?)([a-zA-Z]*)$/

// Matches a decimal number, optionally in exponential notation, e.g. `1.5` or `1.5e-7`.
const decimalRegexp = /^([+-]?)(\d*)(?:\.(\d*))?(?:e([+-]?\d+))?$/i

// Returns `10^exponent` as `BigInt`.
const pow10 = exponent => BigInt(`1${'0'.repeat(exponent)}`)

/**
 * Parses a decimal number string into its exact integer digits and decimal exponent.
 *
 * @param {string} value - The decimal number, e.g. `1.5` or `1.5e-7`.
 * @returns {object|null} The `negative` sign, the `digits` as `BigInt` and the `exponent`, so
 * that the number equals `digits * 10^exponent`, or `null` when the value is not a decimal number.
 */
const parseDecimal = value => {
  const match = value.trim().match(decimalRegexp)
  if (!match || (!match[2] && !match[3])) {
    return null
  }
  const [, sign, integer = '', fraction = '', exponent = '0'] = match

  return {
    negative: sign === '-',
    digits: BigInt(`${integer}${fraction}` || '0'),
    exponent: parseInt(exponent) - fraction.length,
  }
}

/**
 * Formats a scaled integer as a plain decimal string, without exponent and trailing zeros.
 *
 * @param {boolean} negative - Whether the number is negative.
 * @param {bigint} digits - The digits of the number.
 * @param {number} fractionDigits - The amount of digits that belong to the fraction.
 * @returns {string} The formatted number, e.g. `0.00015`.
 */
const formatDecimal = (negative, digits, fractionDigits) => {
  const padded = digits.toString().padStart(fractionDigits + 1, '0')
  const integer = padded.slice(0, padded.length - fractionDigits)
  const fraction = padded.slice(padded.length - fractionDigits).replace(/0+$/, '')
  const sign = negative && digits !== BigInt(0) ? '-' : ''

  return `${sign}${integer}${fraction ? `.${fraction}` : ''}`
}

/**
 * Formats a number as a plain decimal string, without exponent.
 *
 * @param {number} value - The number to format.
 * @returns {string} The formatted number, e.g. `0.00015` instead of `1.5e-4`.
 */
export const formatDurationValue = value => {
  const decimal = parseDecimal(String(value))
  if (!decimal) {
    return String(value)
  }
  const { negative, digits, exponent } = decimal

  return exponent >= 0
    ? formatDecimal(negative, digits * pow10(exponent), 0)
    : formatDecimal(negative, digits, -exponent)
}

/**
 * Converts a duration value from one unit to another, so that the duration stays the same.
 * The conversion uses exact decimal arithmetic and keeps the nanosecond precision of durations.
 *
 * @param {number|string} value - The value in the `from` unit.
 * @param {string} from - The unit of the value.
 * @param {string} to - The unit to convert the value to.
 * @returns {number|string} The value in the `to` unit, or the value as is when it cannot be
 * converted.
 */
export const convertDuration = (value, from, to) => {
  const number = typeof value === 'string' ? parseFloat(value) : value
  if (
    value === '' ||
    typeof number !== 'number' ||
    !isFinite(number) ||
    !(from in unitNanoseconds) ||
    !(to in unitNanoseconds)
  ) {
    return value
  }

  const { negative, digits, exponent } =
    (typeof value === 'string' && parseDecimal(value)) || parseDecimal(String(number))
  const fractionDigits = unitFractionDigits[to]
  const scale = exponent + fractionDigits
  const numerator = digits * unitNanoseconds[from] * (scale >= 0 ? pow10(scale) : BigInt(1))
  const denominator = unitNanoseconds[to] * (scale < 0 ? pow10(-scale) : BigInt(1))
  // Round half away from zero.
  const rounded = (BigInt(2) * numerator + denominator) / (BigInt(2) * denominator)

  return formatDecimal(negative, rounded, fractionDigits)
}

/**
 * Encodes a duration value and unit into a raw duration string.
 *
 * @param {number|string} value - The duration value.
 * @param {string} unit - The duration unit.
 * @returns {string|null} The raw duration, e.g. `150ms`.
 */
export const encodeDuration = (value, unit) => {
  if (value === null) {
    return null
  }

  const encodedValue = typeof value === 'number' ? formatDurationValue(value) : value

  return value ? `${encodedValue}${unit}` : unit
}

/**
 * Decodes a raw duration string into its value and unit.
 *
 * @param {string} rawValue - The raw duration, e.g. `150ms`.
 * @returns {object} The decoded `value` and `unit`.
 */
export const decodeDuration = (rawValue = '') => {
  if (rawValue === null) {
    return { value: '', unit: null }
  }
  const [, value, unit] = rawValue.match(durationRegexp)
  return {
    value: value ? Number(value) : undefined,
    unit: unit || null,
  }
}
