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

import { convertDuration, encodeDuration, formatDurationValue } from './duration-utils'

describe('Duration utils', () => {
  describe('convertDuration', () => {
    it('converts values between units', () => {
      expect(convertDuration(150, 'ms', 's')).toBe('0.15')
      expect(convertDuration(0.15, 's', 'ms')).toBe('150')
      expect(convertDuration(1.5, 'h', 'm')).toBe('90')
      expect(convertDuration(90, 'm', 'h')).toBe('1.5')
      expect(convertDuration(-2.5, 's', 'ms')).toBe('-2500')
      expect(convertDuration(1.5e-7, 's', 'ms')).toBe('0.00015')
    })

    it('preserves precision when converting back and forth', () => {
      expect(convertDuration(1000000000.001, 'ms', 's')).toBe('1000000.000001')
      expect(convertDuration(1000000.000001, 's', 'ms')).toBe('1000000000.001')
      expect(convertDuration(1, 'ms', 'm')).toBe('0.000016666667')
      expect(convertDuration(0.000016666667, 'm', 'ms')).toBe('1')
    })

    it('returns the value as is when it cannot be converted', () => {
      expect(convertDuration('', 's', 'ms')).toBe('')
      expect(convertDuration('abc', 's', 'ms')).toBe('abc')
      expect(convertDuration(5, 'x', 'ms')).toBe(5)
    })
  })

  describe('formatDurationValue', () => {
    it('formats values without exponent and rounding', () => {
      expect(formatDurationValue(1.5e-4)).toBe('0.00015')
      expect(formatDurationValue(1e21)).toBe('1000000000000000000000')
      expect(formatDurationValue(1000000000.001)).toBe('1000000000.001')
    })
  })

  describe('encodeDuration', () => {
    it('encodes values without losing precision', () => {
      expect(encodeDuration(1000000000.001, 'ms')).toBe('1000000000.001ms')
    })
  })
})
