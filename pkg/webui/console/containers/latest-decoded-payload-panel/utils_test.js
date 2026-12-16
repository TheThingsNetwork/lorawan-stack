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

import sharedMessages from '@ttn-lw/lib/shared-messages'

import { degreesToCompass, getPayloadSections } from './utils'

describe('Normalized payload utils', () => {
  describe('degreesToCompass', () => {
    it.each([
      [0, 'N'],
      [11.25, 'NNE'],
      [90, 'E'],
      [180, 'S'],
      [270, 'W'],
      [348.75, 'N'],
      [-22.5, 'NNW'],
      [-360, 'N'],
    ])('converts %d degrees to %s', (degrees, expected) => {
      expect(degreesToCompass(degrees)).toBe(expected)
    })

    it('returns undefined for non-finite values', () => {
      expect(degreesToCompass(NaN)).toBeUndefined()
      expect(degreesToCompass(Infinity)).toBeUndefined()
      expect(degreesToCompass(undefined)).toBeUndefined()
    })
  })

  describe('getPayloadSections', () => {
    it('returns an empty array for empty, array, or empty-domain payloads', () => {
      expect(getPayloadSections(null)).toEqual([])
      expect(getPayloadSections(undefined)).toEqual([])
      expect(getPayloadSections({})).toEqual([])
      expect(getPayloadSections([{ air: { temperature: 20 } }])).toEqual([])
      expect(
        getPayloadSections({
          soil: {},
          air: {},
          wind: {},
          rain: {},
          water: {},
          metering: { water: {} },
          action: { motion: {} },
          position: {},
        }),
      ).toEqual([])
    })

    it('renders sections for all normalized payload domains', () => {
      const timestamp = '2025-07-15T10:35:04Z'
      const sections = getPayloadSections({
        time: timestamp,
        battery: 3.59,
        soil: {
          depth: 15,
          moisture: 42.5,
          temperature: 14.3,
          ec: 1.2,
          pH: 6.8,
          n: 20,
          p: 15,
          k: 30,
        },
        air: {
          location: 'outdoor',
          temperature: 21.5,
          relativeHumidity: 63,
          pressure: 1013.2,
          co2: 415,
          lightIntensity: 1200,
        },
        wind: { speed: 4.2, direction: 90 },
        rain: { intensity: 2.5, cumulative: 14.8 },
        water: { leak: true, temperature: 18.4 },
        metering: { water: { total: 125.6 } },
        action: { motion: { detected: true, count: 5 }, contactState: 'open' },
        position: { latitude: 52.3702, longitude: 4.8952 },
      })

      expect(sections.map(s => s.id)).toEqual([
        'time',
        'battery',
        'soil',
        'air',
        'wind',
        'rain',
        'water',
        'metering',
        'action',
        'position',
      ])

      const byId = Object.fromEntries(sections.map(s => [s.id, s]))

      expect(byId.time.title).toBe(sharedMessages.time)
      expect(byId.time.groups).toEqual([{ value: new Date(timestamp).toLocaleString() }])
      expect(byId.battery.title).toBe(sharedMessages.normalizedPayloadBattery)
      expect(byId.battery.groups).toEqual([{ value: '3.59V' }])
      expect(byId.soil.groups).toEqual([
        { value: '15 cm depth' },
        { value: '42.5% moisture' },
        { value: '14.3°C' },
        { value: '1.2 dS/m' },
        { value: 'pH 6.8' },
        { value: 'Nitrogen 20 ppm' },
        { value: 'Phosphorus 15 ppm' },
        { value: 'Potassium 30 ppm' },
      ])
      expect(byId.air.groups).toEqual([
        { value: 'Outdoor' },
        { value: '21.5°C' },
        { value: '63% relative humidity' },
        { value: '1013.2 hPa' },
        { value: 'CO2 415 ppm' },
        { value: '1200 lux' },
      ])
      expect(byId.wind.groups).toEqual([{ value: '4.2 m/s' }, { value: 'East' }])
      expect(byId.rain.title).toBe(sharedMessages.normalizedPayloadRain)
      expect(byId.rain.groups).toEqual([{ value: '2.5 mm/h' }, { value: '14.8 mm' }])
      expect(byId.water.groups).toEqual([{ value: 'Leak detected' }, { value: '18.4°C' }])
      expect(byId.metering.groups).toEqual([{ value: '125.6L water' }])
      expect(byId.action.groups).toEqual([
        { value: 'Motion detected' },
        { value: '5 motion events' },
        { value: 'Sensor open' },
      ])
      expect(byId.position.groups).toEqual([
        { value: 'Latitude: 52.3702°' },
        { value: 'Longitude: 4.8952°' },
      ])
    })

    it('preserves valid zero and negative numbers and formats false booleans', () => {
      const sections = getPayloadSections({
        battery: 0,
        soil: { depth: 0, moisture: 0, temperature: -5.4, ec: 0, pH: 0, n: 0, p: 0, k: 0 },
        air: { temperature: 0, relativeHumidity: 0, pressure: 0, co2: 0, lightIntensity: 0 },
        wind: { speed: 0, direction: 0 },
        rain: { intensity: 0, cumulative: 0 },
        water: { leak: false, temperature: { min: 0, max: 12.5, avg: 6.2, current: 8.1 } },
        metering: { water: { total: 0 } },
        action: { motion: { detected: false, count: 0 } },
        position: { latitude: -33.8688, longitude: 0 },
      })

      const byId = Object.fromEntries(sections.map(s => [s.id, s.groups]))

      expect(byId.battery).toEqual([{ value: '0V' }])
      expect(byId.soil).toEqual([
        { value: '0 cm depth' },
        { value: '0% moisture' },
        { value: '-5.4°C' },
        { value: '0 dS/m' },
        { value: 'pH 0' },
        { value: 'Nitrogen 0 ppm' },
        { value: 'Phosphorus 0 ppm' },
        { value: 'Potassium 0 ppm' },
      ])
      expect(byId.air).toEqual([
        { value: '0°C' },
        { value: '0% relative humidity' },
        { value: '0 hPa' },
        { value: 'CO2 0 ppm' },
        { value: '0 lux' },
      ])
      expect(byId.wind).toEqual([{ value: '0 m/s' }, { value: 'North' }])
      expect(byId.rain).toEqual([{ value: '0 mm/h' }, { value: '0 mm' }])
      expect(byId.water).toEqual([
        { value: 'No leak detected' },
        { value: 'Min 0°C' },
        { value: 'Max 12.5°C' },
        { value: 'Average 6.2°C' },
        { value: 'Current 8.1°C' },
      ])
      expect(byId.metering).toEqual([{ value: '0L water' }])
      expect(byId.action).toEqual([{ value: 'No motion detected' }, { value: '0 motion events' }])
      expect(byId.position).toEqual([{ value: 'Latitude: -33.8688°' }, { value: 'Longitude: 0°' }])
    })

    it('ignores non-finite numeric values and non-boolean flags and falls back on invalid time', () => {
      const sections = getPayloadSections({
        time: 'not-a-valid-timestamp',
        battery: NaN,
        wind: { speed: Infinity, direction: NaN },
        water: { leak: 'false', temperature: NaN },
        action: { motion: { detected: 0, count: NaN } },
      })

      expect(sections).toEqual([
        expect.objectContaining({ id: 'time', groups: [{ value: 'not-a-valid-timestamp' }] }),
      ])
    })
  })
})
