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

// The length of each unit in milliseconds.
const unitFactors = Object.freeze({
  ms: 1,
  s: 1000,
  m: 60 * 1000,
  h: 60 * 60 * 1000,
})

// Matches a raw duration, e.g. `150ms`, `0.15s` or `1.5e-7s`. The unit consists only of the
// trailing letters, so that the exponent of a number is not taken as part of the unit.
const durationRegexp = /^(.*?)([a-zA-Z]*)$/

/**
 * Formats a number as a plain decimal string, without exponent and floating point noise.
 *
 * @param {number} value - The number to format.
 * @returns {string} The formatted number, e.g. `0.00015` instead of `1.5e-4`.
 */
export const formatDurationValue = value =>
  Number(value.toPrecision(12)).toLocaleString('en-US', {
    useGrouping: false,
    maximumFractionDigits: 20,
  })

/**
 * Converts a duration value from one unit to another, so that the duration stays the same.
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
    !(from in unitFactors) ||
    !(to in unitFactors)
  ) {
    return value
  }

  return formatDurationValue((number * unitFactors[from]) / unitFactors[to])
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
