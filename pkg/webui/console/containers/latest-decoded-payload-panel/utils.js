// Copyright © 2025 The Things Network Foundation, The Things Industries B.V.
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

import { capitalize } from 'lodash'

import {
  IconArrowsDoubleSwNe,
  IconBattery4,
  IconClock,
  IconCloudRain,
  IconCurrentLocation,
  IconDroplet,
  IconPropeller,
  IconRulerMeasure,
  IconSeedling,
  IconWind,
} from '@ttn-lw/components/icon'

import sharedMessages from '@ttn-lw/lib/shared-messages'

const isFiniteNumber = value => typeof value === 'number' && Number.isFinite(value)
const isBoolean = value => typeof value === 'boolean'

const numberItem = (value, format) => (isFiniteNumber(value) ? { value: format(value) } : null)
const booleanItem = (value, truthyLabel, falsyLabel) =>
  isBoolean(value) ? { value: value ? truthyLabel : falsyLabel } : null
const textItem = (value, format = v => v) => (value ? { value: format(value) } : null)

export const directions = {
  N: 'North',
  NNE: 'North North East',
  NE: 'North East',
  ENE: 'East North East',
  E: 'East',
  ESE: 'East South East',
  SE: 'South East',
  SSE: 'South South East',
  S: 'South',
  SSW: 'South South West',
  SW: 'South West',
  WSW: 'West South West',
  W: 'West',
  WNW: 'West North West',
  NW: 'North West',
  NNW: 'North North West',
}

const compassDirections = Object.keys(directions)

export const degreesToCompass = degrees => {
  if (!isFiniteNumber(degrees)) {
    return undefined
  }
  const index = ((Math.round(degrees / 22.5) % 16) + 16) % 16
  return compassDirections[index]
}

const formatTime = time => {
  const parsed = new Date(time)
  return Number.isNaN(parsed.getTime()) ? String(time) : parsed.toLocaleString()
}

const getWaterTemperatureItems = temperature => {
  if (isFiniteNumber(temperature)) {
    return [numberItem(temperature, v => `${v}°C`)]
  }
  if (temperature && typeof temperature === 'object') {
    return [
      numberItem(temperature.min, v => `Min ${v}°C`),
      numberItem(temperature.max, v => `Max ${v}°C`),
      numberItem(temperature.avg, v => `Average ${v}°C`),
      numberItem(temperature.current, v => `Current ${v}°C`),
    ]
  }
  return []
}

export const getPayloadSections = payload => {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    return []
  }

  const sections = []
  const pushSection = (id, title, icon, items) => {
    const groups = items.filter(Boolean)
    if (groups.length > 0) {
      sections.push({ id, title, icon, groups })
    }
  }

  pushSection('time', sharedMessages.time, IconClock, [textItem(payload.time, formatTime)])

  pushSection('battery', sharedMessages.normalizedPayloadBattery, IconBattery4, [
    numberItem(payload.battery, v => `${v}V`),
  ])

  if (payload.soil) {
    pushSection('soil', sharedMessages.normalizedPayloadSoil, IconSeedling, [
      numberItem(payload.soil.depth, v => `${v} cm depth`),
      numberItem(payload.soil.moisture, v => `${v}% moisture`),
      numberItem(payload.soil.temperature, v => `${v}°C`),
      numberItem(payload.soil.ec, v => `${v} dS/m`),
      numberItem(payload.soil.pH, v => `pH ${v}`),
      numberItem(payload.soil.n, v => `Nitrogen ${v} ppm`),
      numberItem(payload.soil.p, v => `Phosphorus ${v} ppm`),
      numberItem(payload.soil.k, v => `Potassium ${v} ppm`),
    ])
  }

  if (payload.air) {
    pushSection('air', sharedMessages.normalizedPayloadAir, IconPropeller, [
      textItem(payload.air.location, capitalize),
      numberItem(payload.air.temperature, v => `${v}°C`),
      numberItem(payload.air.relativeHumidity, v => `${v}% relative humidity`),
      numberItem(payload.air.pressure, v => `${v} hPa`),
      numberItem(payload.air.co2, v => `CO2 ${v} ppm`),
      numberItem(payload.air.lightIntensity, v => `${v} lux`),
    ])
  }

  if (payload.wind) {
    const compassDirection = degreesToCompass(payload.wind.direction)
    pushSection('wind', sharedMessages.normalizedPayloadWind, IconWind, [
      numberItem(payload.wind.speed, v => `${v} m/s`),
      textItem(compassDirection, dir => directions[dir]),
    ])
  }

  if (payload.rain) {
    pushSection('rain', sharedMessages.normalizedPayloadRain, IconCloudRain, [
      numberItem(payload.rain.intensity, v => `${v} mm/h`),
      numberItem(payload.rain.cumulative, v => `${v} mm`),
    ])
  }

  if (payload.water) {
    pushSection('water', sharedMessages.normalizedPayloadWater, IconDroplet, [
      booleanItem(payload.water.leak, 'Leak detected', 'No leak detected'),
      ...getWaterTemperatureItems(payload.water.temperature),
    ])
  }

  if (payload.metering?.water) {
    pushSection('metering', sharedMessages.normalizedPayloadMetering, IconRulerMeasure, [
      numberItem(payload.metering.water.total, v => `${v}L water`),
    ])
  }

  if (payload.action) {
    pushSection('action', sharedMessages.normalizedPayloadAction, IconArrowsDoubleSwNe, [
      booleanItem(payload.action.motion?.detected, 'Motion detected', 'No motion detected'),
      numberItem(payload.action.motion?.count, v => `${v} motion events`),
      textItem(payload.action.contactState, state => `Sensor ${state}`),
    ])
  }

  if (payload.position) {
    pushSection('position', sharedMessages.normalizedPayloadPosition, IconCurrentLocation, [
      numberItem(payload.position.latitude, v => `Latitude: ${v}°`),
      numberItem(payload.position.longitude, v => `Longitude: ${v}°`),
    ])
  }

  return sections
}
