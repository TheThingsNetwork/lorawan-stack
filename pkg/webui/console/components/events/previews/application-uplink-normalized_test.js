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

import React from 'react'
import ReactDOM from 'react-dom'
import { act } from 'react-dom/test-utils'
import { IntlProvider } from 'react-intl'

import ApplicationUpPreview from './application-up'
import ApplicationUplinkNormalizedPreview from './application-uplink-normalized'

const createEvent = (normalizedPayload, overrides = {}) => ({
  name: 'as.up.normalized.forward',
  time: '2025-07-15T10:35:04Z',
  identifiers: [{ device_ids: { dev_addr: '260B1234' } }],
  data: { normalized_payload: normalizedPayload },
  ...overrides,
})

describe('<ApplicationUplinkNormalizedPreview />', () => {
  let container
  let consoleErrorSpy

  beforeEach(() => {
    container = document.createElement('div')
    document.body.appendChild(container)
    consoleErrorSpy = jest.spyOn(console, 'error')
  })

  afterEach(() => {
    act(() => {
      ReactDOM.unmountComponentAtNode(container)
    })
    container.remove()
    container = null
    consoleErrorSpy.mockRestore()
  })

  const renderPreview = element => {
    act(() => {
      ReactDOM.render(
        <IntlProvider locale="en" messages={{}}>
          {element}
        </IntlProvider>,
        container,
      )
    })
  }

  it('renders all normalized payload domains including future domain keys', () => {
    renderPreview(
      <ApplicationUplinkNormalizedPreview
        event={createEvent({
          time: '2025-07-15T10:35:00Z',
          battery: 3.45,
          soil: { moisture: 40 },
          air: { temperature: 21.5 },
          wind: { speed: 3.2 },
          rain: { intensity: 2.5, cumulative: 14.2 },
          water: { leak: false, temperature: 18 },
          metering: { water: { total: 100.5 } },
          action: { motion: { detected: true, count: 2 }, contactState: 'open' },
          position: { latitude: 52.37, longitude: 4.89 },
          energy: { power: 120 },
        })}
      />,
    )

    const text = container.textContent

    expect(text).toContain('2025-07-15T10:35:00Z')
    expect(text).toContain('3.45V')
    expect(text).toContain('Soil')
    expect(text).toContain('Air')
    expect(text).toContain('Wind')
    expect(text).toContain('Rain')
    expect(text).toContain('Water')
    expect(text).toContain('Metering')
    expect(text).toContain('Action')
    expect(text).toContain('Position')
    expect(text).toContain('Energy')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('preserves zero battery and ignores empty, nested-empty, or malformed values', () => {
    renderPreview(
      <ApplicationUplinkNormalizedPreview
        event={createEvent({
          battery: 0,
          soil: {},
          metering: { water: {} },
          water: { leak: false },
        })}
      />,
    )

    expect(container.textContent).toContain('0V')
    expect(container.textContent).not.toContain('Soil')
    expect(container.textContent).not.toContain('Metering')
    expect(container.textContent).toContain('Water')
    expect(consoleErrorSpy).not.toHaveBeenCalled()

    renderPreview(
      <ApplicationUplinkNormalizedPreview
        event={createEvent(null, { identifiers: [], data: { normalized_payload: [] } })}
      />,
    )

    expect(container.textContent).not.toContain('Battery')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('renders unwrapped ApplicationUp uplink_normalized events via ApplicationUpPreview', () => {
    renderPreview(
      <ApplicationUpPreview
        event={createEvent(undefined, {
          data: {
            '@type': 'type.googleapis.com/ttn.lorawan.v3.ApplicationUp',
            uplink_normalized: {
              normalized_payload: {
                rain: { intensity: 1.2, cumulative: 5.6 },
                position: { latitude: 52.37, longitude: 4.89 },
              },
            },
          },
        })}
      />,
    )

    expect(container.textContent).toContain('Rain')
    expect(container.textContent).toContain('Position')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })
})
